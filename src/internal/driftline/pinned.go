package driftline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const AppliedPath = MetadataDirectoryPath + "/applied.json"

var fullSHA = regexp.MustCompile("^[a-f0-9]{40}$")
var errUnsafe = errors.New("unsafe target path")

// A receipt is reproducible from the previous immutable source and the
// manifest. Never accept the local file list or hashes as authority to delete.
type receipt struct {
	Version  int               `json:"version"`
	Commit   string            `json:"commit"`
	Manifest string            `json:"manifest_sha256"`
	Files    map[string]string `json:"files_sha256"`
}

func encodeReceipt(p Plan) []byte {
	r := receipt{1, p.Commit, hashBytes([]byte(FormatSyncManifest(p.NextSyncManifest))), map[string]string{}}
	for _, c := range p.Changes {
		if c.SourcePath != "" {
			r.Files[c.Target] = hashBytes(c.SourceBytes)
		}
	}
	data, _ := json.MarshalIndent(r, "", "  ")
	return append(data, '\n')
}

func readReceipt(root string) ([]byte, error) {
	path := filepath.Join(root, AppliedPath)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errUnsafe
	}
	data, _, err := readRegularFileNoFollow(path)
	return data, err
}

func checkPinnedPaths(root string, m SyncManifest, contract Contract) error {
	paths := map[string]bool{GitIgnorePath: true}
	for _, e := range SyncEntries(m) {
		paths[e.Path] = true
	}
	for _, e := range ContractEntries(contract) {
		if e.Mode == ModeManaged {
			paths[e.Path] = true
		}
	}
	for _, name := range sortedStringKeys(paths) {
		if err := checkPath(root, name); err != nil {
			return err
		}
	}
	return nil
}

func checkPath(root, name string) error {
	path := root
	parts := strings.Split(name, "/")
	missing := false
	for i, part := range parts {
		if strings.EqualFold(part, ".git") || strings.EqualFold(part, MetadataDirectoryPath) || strings.ContainsAny(part, ":\x00") || strings.TrimRight(part, ". ") != part {
			return errUnsafe
		}
		if missing {
			continue
		}
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			missing = true
			continue
		}
		if err != nil {
			return err
		}
		if (i < len(parts)-1 && !info.IsDir()) || (i == len(parts)-1 && !info.Mode().IsRegular()) {
			return fmt.Errorf("%w: %s", errUnsafe, name)
		}
	}
	return nil
}

// Cache only for one invocation so apply can repeat all local checks without
// performing network I/O between validation and mutation.
type pinnedSource struct {
	SourceClient
	files map[[3]string][]byte
}

func (s pinnedSource) ReadFile(repo, sha, path string) ([]byte, error) {
	key := [3]string{repo, sha, path}
	if data, ok := s.files[key]; ok {
		return data, nil
	}
	data, err := s.SourceClient.ReadFile(repo, sha, path)
	if err == nil {
		s.files[key] = data
	}
	return data, err
}

type PinnedPlan struct {
	Plan
	Hold          string
	ReceiptStatus Status
	before        map[string]string
	previous      []byte
	opts          PlanOptions
}

func BuildPinnedPlan(root, commit string, source SourceClient) (PinnedPlan, error) {
	if !fullSHA.MatchString(strings.ToLower(commit)) {
		return PinnedPlan{}, errors.New("--commit requires a full 40-digit hex SHA")
	}
	opts := PlanOptions{TargetDir: metadataRoot(root), Commit: strings.ToLower(commit), Source: pinnedSource{source, make(map[[3]string][]byte)}}
	return planPinned(opts)
}

func planPinned(opts PlanOptions) (result PinnedPlan, err error) {
	result.opts = opts
	defer func() {
		if errors.Is(err, errUnsafe) {
			result.Hold = err.Error()
			err = nil
		}
	}()
	if _, err = inspectMetadataDirectory(opts.TargetDir, false); err != nil {
		return result, err
	}
	result.previous, err = readReceipt(opts.TargetDir)
	if err != nil {
		return result, err
	}
	result.Plan, err = BuildPlan(opts)
	if err != nil {
		return result, err
	}
	if result.HasConflicts() {
		result.Hold = "ownership conflict"
		return result, nil
	}
	baseline := result.Plan
	if result.previous != nil {
		var r receipt
		if json.Unmarshal(result.previous, &r) != nil || !fullSHA.MatchString(r.Commit) {
			result.Hold = "invalid applied record"
			return result, nil
		}
		if r.Manifest != hashBytes([]byte(FormatSyncManifest(result.SyncManifest))) {
			result.Hold = "manifest changed"
			return result, nil
		}
		if r.Commit != opts.Commit {
			old := opts
			old.Commit = r.Commit
			baseline, err = BuildPlan(old)
			if err != nil {
				return result, err
			}
		}
		if !bytes.Equal(result.previous, encodeReceipt(baseline)) {
			result.Hold = "applied record does not match previous source"
			return result, nil
		}
	}
	if baseline.HasDrift() {
		result.Hold = "local drift from previous commit"
		if result.previous == nil {
			result.Hold = "initialize with an exactly matching commit"
		}
		return result, nil
	}
	result.before = map[string]string{}
	for _, c := range baseline.Changes {
		if c.SourcePath != "" {
			result.before[c.Target] = hashBytes(c.SourceBytes)
		}
	}
	for _, plan := range []Plan{baseline, result.Plan} {
		for _, c := range plan.Changes {
			if c.SourcePath != "" && c.SourcePath != c.Target {
				result.Hold = "unexpected target path"
				return result, nil
			}
		}
	}
	if result.previous == nil {
		result.ReceiptStatus = StatusAdd
	} else if !bytes.Equal(result.previous, encodeReceipt(result.Plan)) {
		result.ReceiptStatus = StatusUpdate
	}
	return result, nil
}

func (r TargetRepository) ApplyPinned(p PinnedPlan) error {
	if p.Hold != "" || metadataRoot(r.Root) != p.opts.TargetDir {
		return errors.New("cannot apply held or mismatched plan")
	}
	fresh, err := planPinned(p.opts)
	if err != nil {
		return err
	}
	if fresh.Hold != "" || !bytes.Equal(p.previous, fresh.previous) || !bytes.Equal(encodeReceipt(p.Plan), encodeReceipt(fresh.Plan)) {
		return errors.New("stale pinned plan")
	}
	if fresh.ReceiptStatus == "" && !fresh.HasDrift() {
		return nil
	}
	temp, err := os.CreateTemp(filepath.Join(r.Root, MetadataDirectoryPath), ".applied-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	next := encodeReceipt(fresh.Plan)
	_, writeErr := temp.Write(next)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return err
	}
	r.before = fresh.before
	if err := r.Apply(fresh.Plan); err != nil {
		return err
	}
	verified, err := BuildPlan(p.opts)
	if err != nil {
		return err
	}
	if verified.HasDrift() || !bytes.Equal(next, encodeReceipt(verified)) {
		return errors.New("failed to verify applied files")
	}
	prior, err := readReceipt(r.Root)
	if err != nil {
		return err
	}
	if !bytes.Equal(prior, p.previous) {
		return errors.New("applied record changed")
	}
	return os.Rename(temp.Name(), filepath.Join(r.Root, AppliedPath))
}

func (r TargetRepository) verifyTarget(c Change) error {
	if err := checkPath(metadataRoot(r.Root), c.Target); err != nil {
		return err
	}
	data, _, err := readRegularFileNoFollow(c.TargetPath)
	if errors.Is(err, os.ErrNotExist) && c.Status == StatusAdd {
		return nil
	}
	if err != nil {
		return err
	}
	if hashBytes(data) != r.before[c.Target] {
		return fmt.Errorf("target changed: %s", c.Target)
	}
	return nil
}

// Replace the directory entry so writes cannot modify a target-owned hard link.
func (r TargetRepository) replacePinned(c Change) error {
	if err := r.verifyTarget(c); err != nil {
		return err
	}
	dir := filepath.Dir(c.TargetPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".driftline-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	mode := os.FileMode(0644)
	if c.Status == StatusUpdate {
		info, err := os.Lstat(c.TargetPath)
		if err != nil {
			f.Close()
			return err
		}
		mode = info.Mode().Perm()
	}
	_, writeErr := f.Write(c.SourceBytes)
	if err := errors.Join(writeErr, f.Chmod(mode), f.Close()); err != nil {
		return err
	}
	if err := r.verifyTarget(c); err != nil {
		return err
	}
	if c.Status == StatusAdd {
		return os.Link(f.Name(), c.TargetPath)
	}
	return os.Rename(f.Name(), c.TargetPath)
}
