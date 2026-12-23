package e2e

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/e2etest"
)

// The fixture is a google root module, whose google and google-beta provider blocks
// (one aliased) set default_labels, and a child module without a provider block.
func TestGoogleLabels(t *testing.T) {
	const rule = "metadata_google_labels"
	issue := func(severity, msg, file string, line, col int) e2etest.Issue {
		return e2etest.Issue{Rule: rule, Severity: severity, Message: msg, File: file, Line: line, Column: col}
	}
	root := []e2etest.Issue{
		issue("error", `missing required label "dir" = "."`, "main.tf", 9, 1),
		issue("error", `label "project" is "other", expected "myproject"`, "main.tf", 15, 24),
		issue("warning", `unresolved required label "dir" = ".": labels are not fully known without a plan`, "main.tf", 20, 12),
		issue("error", `label "project" is "beta", expected "myproject"`, "main.tf", 26, 14),
		issue("error", `label "project" is "eu", expected "myproject"`, "main.tf", 32, 14),
		issue("error", `missing required label "project" = "myproject"`, "main.tf", 37, 12),
		issue("error", `label "dir" is ".", expected "modules/child"`, "modules/child/main.tf", 6, 43),
	}

	t.Run("--recursive: the caller's defaults are unseen in the child module", func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/google")
		want := append(root,
			issue("warning",
				`unresolved required label "project" = "myproject": the default_labels of provider "google" are not visible in this module (unseen_provider_defaults = "unresolved")`,
				"modules/child/main.tf", 11, 12),
			issue("warning",
				`unresolved required label "project" = "myproject": the default_labels of provider "google-beta" are not visible in this module (unseen_provider_defaults = "unresolved")`,
				"modules/child/main.tf", 17, 14))
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})

	t.Run(`--recursive with unseen_provider_defaults = "none"`, func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/google")
		writeConfig(t, repo, `
plugin "terraform" {
  enabled = false
}
plugin "metadata" {
  enabled                  = true
  unseen_provider_defaults = "none"
}
rule "metadata_google_labels" {
  enabled  = true
  required = { project = "myproject", dir = "{{ module_dir }}" }
  exclude  = ["google_compute_instance"]
}`)
		want := append(root,
			issue("error", `missing required label "project" = "myproject"`, "modules/child/main.tf", 11, 12),
			issue("error", `missing required label "project" = "myproject"`, "modules/child/main.tf", 17, 14))
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})
}
