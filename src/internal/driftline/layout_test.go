package driftline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRequiredRepositoryFilesExist(t *testing.T) {
	root := repoRoot(t)

	for _, name := range []string{"tombi.toml", "cliff.toml"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Errorf("required file %s is missing: %v", name, err)
		}
	}

	ignored := gitIgnoreEntries(t, root)
	manifest, err := LoadSyncManifest(root)
	if err != nil {
		t.Fatalf("load Sync manifest: %v", err)
	}
	for _, entry := range SyncEntries(manifest) {
		if ignored[entry.Path] {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, entry.Path)); err != nil {
			t.Errorf("Sync manifest managed file %s (%s) is missing: %v", entry.Key, entry.Path, err)
		}
	}

	workflow := filepath.Join(root, ".github/workflows/00-weekly-merged-prs-report.yaml")
	data, err := os.ReadFile(workflow)
	if err != nil {
		t.Fatalf("read weekly changelog workflow: %v", err)
	}
	if strings.Contains(string(data), "config: cliff.toml") {
		if _, err := os.Stat(filepath.Join(root, "cliff.toml")); err != nil {
			t.Errorf("weekly changelog workflow requires cliff.toml: %v", err)
		}
	}
}

func gitIgnoreEntries(t *testing.T, root string) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	ignored := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ignored[line] = true
	}
	return ignored
}
