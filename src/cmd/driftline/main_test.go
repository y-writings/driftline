package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	oldSHA   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	newSHA   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	manifest = "version = 2\n[source]\nrepository = \"org/repo\"\nref = \"moving\"\n[files.g]\na = \"dir/a\"\nb = \"b\"\n"
	record   = ".driftline/applied.json"
	syncFile = ".driftline/sync.toml"
)

type fixtureTransport struct{}

func (fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	sha := req.URL.Query().Get("ref")
	if sha != oldSHA && sha != newSHA {
		return nil, errors.New("unexpected ref")
	}
	files := map[string]string{
		".driftline/contract.toml": "version = 2\n[files.g]\na = {path=\"dir/a\",mode=\"managed\"}\nb = {path=\"b\",mode=\"managed\"}",
		"dir/a":                    "original", "b": "obsolete",
	}
	if sha == newSHA {
		files[".driftline/contract.toml"] = strings.Replace(files[".driftline/contract.toml"], "b = {path=\"b\"", "c = {path=\"c\"", 1)
		files["dir/a"] = "changed"
		files["c"] = "added"
	}
	data, ok := files[strings.TrimPrefix(req.URL.Path, "/repos/org/repo/contents/")]
	if !ok {
		return nil, errors.New("unknown path")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{}}, nil
}

func TestPinnedCLI(t *testing.T) {
	if os.Getenv("DRIFTLINE_CLI_TEST") == "1" {
		http.DefaultTransport = fixtureTransport{}
		os.Args = os.Args[3:]
		main()
		os.Exit(0)
	}
	for _, scenario := range []string{"clean", "edit", "delete", "collision", "metadata", "manifest", "symlink", "parent", "bootstrap"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			path := func(name string) string { return filepath.Join(root, name) }
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			put := func(name, value string) {
				must(os.MkdirAll(filepath.Dir(path(name)), 0755))
				must(os.WriteFile(path(name), []byte(value), 0644))
			}
			read := func(name string) string { data, err := os.ReadFile(path(name)); must(err); return string(data) }
			run := func(command, sha, status string, code int, extra ...string) string {
				t.Helper()
				args := []string{"-test.run=^TestPinnedCLI$", "--", "driftline", command, "--target-dir", root, "--commit", sha}
				cmd := exec.Command(os.Args[0], append(args, extra...)...)
				cmd.Env = append(os.Environ(), "DRIFTLINE_CLI_TEST=1", "GITHUB_TOKEN=")
				var out, stderr bytes.Buffer
				cmd.Stdout = &out
				cmd.Stderr = &stderr
				err := cmd.Run()
				var reply struct{ Status string }
				if cmd.ProcessState.ExitCode() != code || json.Unmarshal(out.Bytes(), &reply) != nil || reply.Status != status || strings.Contains(out.String(), "original") {
					t.Fatalf("%v: %s %s", err, &out, &stderr)
				}
				return out.String()
			}
			put(syncFile, manifest)
			put("dir/a", "original")
			put("b", "obsolete")
			run("plan", oldSHA, "safe", 2)
			if _, err := os.Stat(path(record)); !os.IsNotExist(err) {
				t.Fatal("preview wrote record")
			}
			if scenario == "bootstrap" {
				run("update", newSHA, "held", 3)
				if read("b") != "obsolete" || read("dir/a") != "original" {
					t.Fatal("unsafe bootstrap")
				}
				return
			}
			run("update", oldSHA, "applied", 0)
			switch scenario {
			case "edit":
				put("b", "local")
			case "delete":
				must(os.Remove(path("dir/a")))
			case "collision":
				put("c", "local")
			case "metadata":
				put(record, "{}")
			case "manifest":
				put(syncFile, strings.Replace(manifest, "\"b\"", "\"other\"", 1))
			case "symlink":
				must(os.Remove(path("b")))
				must(os.Symlink("dir/a", path("b")))
			case "parent":
				must(os.Rename(path("dir"), path("other")))
				must(os.Symlink("other", path("dir")))
			case "clean":
				must(os.Link(path("dir/a"), path("alias")))
				run("plan", "abc", "error", 1)
				run("plan", strings.Repeat("c", 40), "error", 1)
				run("update", newSHA, "error", 1, "--force", "g.a")
				out := run("plan", newSHA, "safe", 2)
				for _, s := range []string{"add", "update", "remove"} {
					if !strings.Contains(out, "\"status\":\""+s+"\"") {
						t.Fatal(out)
					}
				}
				if read("dir/a") != "original" || read("b") != "obsolete" {
					t.Fatal("plan mutated target")
				}
				run("update", newSHA, "applied", 0)
				run("plan", newSHA, "unchanged", 0)
				run("update", newSHA, "unchanged", 0)
				if read("alias") != "original" || read("dir/a") != "changed" || read("c") != "added" || !strings.Contains(read(syncFile), "moving") || !strings.Contains(read(record), newSHA) {
					t.Fatal("bad apply")
				}
				if _, err := os.Stat(path("b")); !os.IsNotExist(err) {
					t.Fatal("stale target remains")
				}
				return
			}
			before := func() string {
				var s string
				for _, name := range []string{syncFile, record, "dir/a", "b", "c"} {
					data, err := os.ReadFile(path(name))
					if err == nil {
						s += name + string(data)
					}
				}
				return s
			}
			original := before()
			run("plan", newSHA, "held", 3)
			run("update", newSHA, "held", 3)
			if before() != original {
				t.Fatal("held update mutated target")
			}
		})
	}
}
