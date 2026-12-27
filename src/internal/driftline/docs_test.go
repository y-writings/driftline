package driftline

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestAgentFacingDocsUseCanonicalSources(t *testing.T) {
	root := repoRoot(t)
	docs := []string{"AGENTS.md", "README.md", "CONTEXT.md"}
	staleEverywhere := []string{
		"docs/superpowers",
		".driftline-source.toml",
		".driftline-target.toml",
		".driftline-source.yaml",
		".driftline-target.yaml",
	}
	staleInUserDocs := []string{
		"path_overrides",
		"if_not_exists",
	}

	for _, name := range docs {
		path := filepath.Join(root, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := string(data)
		needles := staleEverywhere
		if name != "AGENTS.md" {
			needles = append(append([]string{}, staleEverywhere...), staleInUserDocs...)
		}
		for _, needle := range needles {
			if strings.Contains(text, needle) {
				t.Errorf("%s still mentions removed surface %q; use CONTEXT.md, README.md, and src/ instead", name, needle)
			}
		}
		for _, linked := range markdownLocalLinks(text) {
			target := filepath.Join(root, linked)
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s links to missing path %q", name, linked)
			}
		}
	}

	agents, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CONTEXT.md", "README.md", ".driftline/contract.toml", ".driftline/sync.toml"} {
		if !strings.Contains(string(agents), want) {
			t.Errorf("AGENTS.md must name canonical source %q", want)
		}
	}
}

func markdownLocalLinks(text string) []string {
	re := regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)
	var links []string
	for _, match := range re.FindAllStringSubmatch(text, -1) {
		target := match[1]
		if strings.Contains(target, "://") || strings.HasPrefix(target, "#") {
			continue
		}
		target = strings.Split(target, "#")[0]
		if target == "" {
			continue
		}
		links = append(links, target)
	}
	return links
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found from test working directory")
		}
		dir = parent
	}
}
