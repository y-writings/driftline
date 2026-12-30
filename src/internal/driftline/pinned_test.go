package driftline

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinnedPartialFailureKeepsPreviousRecord(t *testing.T) {
	root := t.TempDir()
	old, next := strings.Repeat("a", 40), strings.Repeat("b", 40)
	source := fakeSourceClient{files: map[string][]byte{
		"org/repo@" + old + ":" + ContractPath:  []byte("version = 2\n[files.g]\na = {path=\"a\",mode=\"managed\"}"),
		"org/repo@" + old + ":a":                []byte("original"),
		"org/repo@" + next + ":" + ContractPath: []byte("version = 2\n[files.g]\nb = {path=\"b\",mode=\"managed\"}"),
		"org/repo@" + next + ":b":               []byte("new"),
	}}
	writeTargetRepositoryTestFile(t, root, SyncManifestPath, "version = 2\n[source]\nrepository=\"org/repo\"\nref=\"main\"\n[files.g]\na=\"a\"")
	writeTargetRepositoryTestFile(t, root, "a", "original")
	plan := func(commit string) PinnedPlan {
		p, err := BuildPinnedPlan(root, commit, source)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	r := TargetRepository{Root: root}
	if err := r.ApplyPinned(plan(old)); err != nil {
		t.Fatal(err)
	}
	p := plan(next)
	writeTargetRepositoryTestFile(t, root, "a", "local")
	if err := r.ApplyPinned(p); err == nil {
		t.Fatal("applied stale plan")
	}
	writeTargetRepositoryTestFile(t, root, "a", "original")
	injected := errors.New("manifest commit failed")
	r.prepareSyncManifestRewrite = func(string, SyncManifest) (func() error, func() error, error) {
		return func() error { return injected }, func() error { return nil }, nil
	}
	if err := r.ApplyPinned(plan(next)); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, AppliedPath))
	if err != nil || !strings.Contains(string(data), old) || plan(next).Hold == "" {
		t.Fatal("advanced record or accepted partial state")
	}
}

func TestPinnedGitIgnoreChecksOnlyGeneratedSection(t *testing.T) {
	root := t.TempDir()
	sha := strings.Repeat("c", 40)
	source := fakeSourceClient{files: map[string][]byte{
		"org/repo@" + sha + ":" + ContractPath: []byte("version = 2\n[gitignore]\nentries=[\"generated\"]"),
	}}
	writeTargetRepositoryTestFile(t, root, SyncManifestPath, "version = 2\n[source]\nrepository=\"org/repo\"\nref=\"main\"")
	section := string(renderGitIgnoreSection("org/repo", []string{"generated"}, []byte("\n")))
	writeTargetRepositoryTestFile(t, root, GitIgnorePath, section)
	plan := func() PinnedPlan {
		p, err := BuildPinnedPlan(root, sha, source)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := (TargetRepository{Root: root}).ApplyPinned(plan()); err != nil {
		t.Fatal(err)
	}
	writeTargetRepositoryTestFile(t, root, GitIgnorePath, "local\n"+section)
	if p := plan(); p.Hold != "" || p.HasDrift() {
		t.Fatal("target-owned content should be preserved")
	}
	writeTargetRepositoryTestFile(t, root, GitIgnorePath, strings.Replace(section, "generated", "local", 1))
	if plan().Hold == "" {
		t.Fatal("ignored local edit inside section")
	}
}
