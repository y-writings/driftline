package driftline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestREADMECommandsListCLICommands(t *testing.T) {
	root := repoRoot(t)
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	usage, err := os.ReadFile(filepath.Join(root, "src/internal/driftline/commands/run.go"))
	if err != nil {
		t.Fatalf("read CLI usage: %v", err)
	}

	section := markdownSection(string(readme), "Commands")
	if section == "" {
		t.Fatal("README.md must have a Commands section")
	}
	commands := cliCommandNames(string(usage))
	if len(commands) == 0 {
		t.Fatal("CLI usage must list commands")
	}
	for _, command := range commands {
		want := "driftline " + command
		if !strings.Contains(section, want) {
			t.Errorf("README Commands must list `%s`", want)
		}
	}
}

func markdownSection(text, heading string) string {
	marker := "## " + heading
	start := strings.Index(text, marker)
	if start < 0 {
		return ""
	}
	rest := text[start+len(marker):]
	next := strings.Index(rest, "\n## ")
	if next < 0 {
		return rest
	}
	return rest[:next]
}

func cliCommandNames(usage string) []string {
	start := strings.Index(usage, "commands:\n")
	if start < 0 {
		return nil
	}
	rest := usage[start+len("commands:\n"):]
	end := strings.Index(rest, "\n\n")
	if end >= 0 {
		rest = rest[:end]
	}
	var names []string
	for _, line := range strings.Split(rest, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		names = append(names, fields[0])
	}
	return names
}
