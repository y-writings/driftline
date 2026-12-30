package commands

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/y-writings/driftline/src/internal/driftline"
)

var errChanges = errors.New("safe changes")
var errHeld = errors.New("update held")

func ExitCode(err error) int {
	switch err {
	case nil:
		return 0
	case errChanges:
		return 2
	case errHeld:
		return 3
	default:
		return 1
	}
}

type action struct {
	Path   string           `json:"path"`
	Status driftline.Status `json:"status"`
	Key    string           `json:"key,omitempty"`
}
type report struct {
	Status  string   `json:"status"`
	Commit  string   `json:"commit,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	Changes []action `json:"changes"`
}

func runPinned(source driftline.SourceClient, opts UpdateOptions, preview bool, out io.Writer, err error) (result error) {
	response := report{Status: "error", Changes: []action{}}
	defer func() {
		if result != nil && ExitCode(result) == 1 {
			response.Status = "error"
		}
		if writeErr := json.NewEncoder(out).Encode(response); writeErr != nil {
			result = writeErr
		}
	}()
	if err != nil {
		return err
	}
	if opts.ForceKey != "" {
		return errors.New("--force is incompatible with pinned operations")
	}
	p, err := driftline.BuildPinnedPlan(opts.TargetDir, opts.Commit, source)
	if err != nil {
		return err
	}
	response.Commit = p.Commit
	for _, c := range driftline.SortedChanges(p.Changes) {
		if c.ID == "" {
			continue
		}
		path := c.Target
		if c.Status == driftline.StatusSyncManifestAdd || c.Status == driftline.StatusSyncManifestRemove {
			path = driftline.SyncManifestPath
		}
		response.Changes = append(response.Changes, action{path, c.Status, c.ID})
	}
	if p.GitIgnore != nil {
		response.Changes = append(response.Changes, action{driftline.GitIgnorePath, p.GitIgnore.Status, "gitignore-section"})
	}
	if p.Hold != "" {
		response.Status = "held"
		response.Reason = p.Hold
		return errHeld
	}
	if p.ReceiptStatus != "" {
		response.Changes = append(response.Changes, action{driftline.AppliedPath, p.ReceiptStatus, ""})
	}
	if !p.HasDrift() && p.ReceiptStatus == "" {
		response.Status = "unchanged"
		return nil
	}
	if preview {
		response.Status = "safe"
		return errChanges
	}
	if err := (driftline.TargetRepository{Root: opts.TargetDir}).ApplyPinned(p); err != nil {
		return err
	}
	response.Status = "applied"
	return nil
}
