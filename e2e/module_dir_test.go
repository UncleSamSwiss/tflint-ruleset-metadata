// Package e2e runs the real tflint binary with this plugin. See internal/e2etest.
package e2e

import (
	"os"
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/e2etest"
)

func TestMain(m *testing.M) { os.Exit(e2etest.Main(m)) }

// The fixture is a root → child → grandchild module tree, with base_dir = "root" in
// the plugin block. Each module has a resource with the correct {{ module_dir }} value
// and one with a wrong value, whose message shows the computed Module Directory.
func TestModuleDirIsTheSameHoweverTflintIsInvoked(t *testing.T) {
	repo := e2etest.Repo(t, "testdata/e2e/module_dir")
	wrong := func(file, moduleDir string) e2etest.Issue {
		return e2etest.Issue{
			Rule:     "metadata_azurerm_tags",
			Severity: "error",
			Message:  `tag "dir" is "wrong", expected "` + moduleDir + `"`,
			File:     file,
			Line:     12,
			Column:   18,
		}
	}
	grandchild := wrong("root/modules/child/grandchild/main.tf", "modules/child/grandchild")
	grandchild.Line = 8
	// Each module checked exactly once: no duplicates from parents checking children.
	want := []e2etest.Issue{
		wrong("root/main.tf", "."),
		wrong("root/modules/child/main.tf", "modules/child"),
		grandchild,
	}
	modules := []string{"root", "root/modules/child", "root/modules/child/grandchild"}

	t.Run("plain run in each module", func(t *testing.T) {
		var got []e2etest.Issue
		for _, m := range modules {
			got = append(got, e2etest.Run(t, repo, m)...)
		}
		e2etest.AssertIssues(t, want, got)
	})
	t.Run("--chdir to each module", func(t *testing.T) {
		var got []e2etest.Issue
		for _, m := range modules {
			got = append(got, e2etest.Run(t, repo, "", "--chdir="+m)...)
		}
		e2etest.AssertIssues(t, want, got)
	})
	t.Run("--recursive from the repo root", func(t *testing.T) {
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})
	t.Run("--chdir --recursive", func(t *testing.T) {
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--chdir=root", "--recursive"))
	})
	t.Run("--recursive from a nested directory", func(t *testing.T) {
		e2etest.AssertIssues(t, want[1:], e2etest.Run(t, repo, "root/modules", "--recursive"))
	})
}
