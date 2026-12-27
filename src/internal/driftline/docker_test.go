package driftline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerfileRuntimeInstallsGit(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "Dockerfile"))
	if err != nil {
		t.Fatalf("read Dockerfile: %v", err)
	}
	runtime := dockerfileStage(string(data), "runtime")
	if runtime == "" {
		t.Fatal("Dockerfile must declare a runtime stage")
	}
	if !dockerfileStageInstallsPackage(runtime, "git") {
		t.Fatal("Dockerfile runtime stage must install git; driftline diff shells out to git")
	}
}

func dockerfileStage(text, name string) string {
	marker := " AS " + name
	start := strings.Index(text, marker)
	if start < 0 {
		return ""
	}
	rest := text[start+len(marker):]
	next := strings.Index(rest, "\nFROM ")
	if next < 0 {
		return rest
	}
	return rest[:next]
}

func dockerfileStageInstallsPackage(stage, pkg string) bool {
	for _, line := range strings.Split(stage, "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "apt-get install") {
			continue
		}
		for _, field := range strings.Fields(line) {
			if field == pkg {
				return true
			}
		}
	}
	return false
}
