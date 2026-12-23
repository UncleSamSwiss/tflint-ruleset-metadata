// Package e2etest runs the real tflint binary with this plugin on fixture repositories.
//
// Usage, in a test package:
//
//	func TestMain(m *testing.M) { os.Exit(e2etest.Main(m)) }
//
//	func TestX(t *testing.T) {
//		repo := e2etest.Repo(t, "testdata/e2e/my_fixture")
//		issues := e2etest.Run(t, repo, "some/module")
//		...
//	}
//
// The tests are skipped when tflint is not on PATH, unless TFLINT_E2E is set (as in
// CI), which turns a missing tflint into a failure.
package e2etest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

var pluginDir string

// Main builds the plugin into a temporary plugin directory, runs the tests and cleans
// up. Call it from TestMain.
func Main(m *testing.M) int {
	dir, err := os.MkdirTemp("", "tflint-ruleset-metadata-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if _, err := exec.LookPath("tflint"); err == nil {
		if err := buildPlugin(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		pluginDir = dir
	}
	return m.Run()
}

func buildPlugin(dir string) error {
	root, err := ModuleRoot()
	if err != nil {
		return err
	}
	name := "tflint-ruleset-metadata"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, name), ".")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("building the plugin: %w\n%s", err, out)
	}
	return nil
}

// ModuleRoot returns the directory of this repository's go.mod.
func ModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}

func requireTflint(t *testing.T) {
	t.Helper()
	if pluginDir != "" {
		return
	}
	if os.Getenv("TFLINT_E2E") != "" {
		t.Fatal("TFLINT_E2E is set, but tflint is not on PATH (or TestMain does not call e2etest.Main)")
	}
	t.Skip("tflint is not on PATH; set TFLINT_E2E=1 to require it")
}

// Repo copies fixture (a directory relative to the repository root) into a temporary
// directory, makes it a Repo Root by adding an empty .git directory, and returns its
// absolute path. The fixture's .tflint.hcl is used for every Run.
func Repo(t *testing.T, fixture string) string {
	t.Helper()
	requireTflint(t)
	root, err := ModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.CopyFS(repo, os.DirFS(filepath.Join(root, filepath.FromSlash(fixture)))); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

// Issue is a tflint issue, with its file relative to the repository and written with
// forward slashes, so issues compare equal however tflint was invoked.
type Issue struct {
	Rule     string
	Severity string
	Message  string
	File     string
	Line     int
	Column   int
}

func (i Issue) String() string {
	return fmt.Sprintf("%s:%d:%d: %s [%s] %s", i.File, i.Line, i.Column, i.Rule, i.Severity, i.Message)
}

// Run runs tflint in dir (relative to repo, "" or "." for repo itself) with args, using
// repo's .tflint.hcl, and returns the issues sorted by file and position.
// The run fails the test if tflint reports errors.
func Run(t *testing.T, repo, dir string, args ...string) []Issue {
	t.Helper()
	requireTflint(t)
	cwd := filepath.Join(repo, filepath.FromSlash(dir))
	// tflint looks for .tflint.hcl in each module directory, so pass it explicitly.
	full := append([]string{"--format=json", "--config=" + filepath.Join(repo, ".tflint.hcl")}, args...)
	cmd := exec.Command("tflint", full...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "TFLINT_PLUGIN_DIR="+pluginDir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if _, ok := err.(*exec.ExitError); err != nil && !ok {
		t.Fatalf("running tflint: %s", err)
	}

	var out struct {
		Issues []struct {
			Rule struct {
				Name     string `json:"name"`
				Severity string `json:"severity"`
			} `json:"rule"`
			Message string `json:"message"`
			Range   struct {
				Filename string `json:"filename"`
				Start    struct {
					Line   int `json:"line"`
					Column int `json:"column"`
				} `json:"start"`
			} `json:"range"`
		} `json:"issues"`
		Errors []json.RawMessage `json:"errors"`
	}
	if jerr := json.Unmarshal(stdout.Bytes(), &out); jerr != nil {
		t.Fatalf("tflint %s in %s: %v (%s)\nstdout:\n%s\nstderr:\n%s", strings.Join(full, " "), dir, jerr, err, stdout.String(), stderr.String())
	}
	if len(out.Errors) > 0 {
		t.Fatalf("tflint %s in %s reported errors:\n%s\nstderr:\n%s", strings.Join(full, " "), dir, stdout.String(), stderr.String())
	}

	issues := make([]Issue, 0, len(out.Issues))
	for _, i := range out.Issues {
		// Filenames are relative to where tflint was started.
		file := i.Range.Filename
		if !filepath.IsAbs(file) {
			file = filepath.Join(cwd, file)
		}
		rel, rerr := filepath.Rel(repo, file)
		if rerr != nil {
			t.Fatal(rerr)
		}
		issues = append(issues, Issue{
			Rule:     i.Rule.Name,
			Severity: i.Rule.Severity,
			Message:  i.Message,
			File:     filepath.ToSlash(rel),
			Line:     i.Range.Start.Line,
			Column:   i.Range.Start.Column,
		})
	}
	sort.Slice(issues, func(a, b int) bool { return issues[a].String() < issues[b].String() })
	return issues
}

// AssertIssues fails the test unless got equals want, ignoring order but not duplicates.
func AssertIssues(t *testing.T, want, got []Issue) {
	t.Helper()
	if w, g := lines(want), lines(got); w != g {
		t.Fatalf("issues differ\nwant:\n%s\ngot:\n%s", w, g)
	}
}

func lines(issues []Issue) string {
	s := make([]string, len(issues))
	for i, issue := range issues {
		s[i] = "  " + issue.String()
	}
	sort.Strings(s)
	return strings.Join(s, "\n")
}
