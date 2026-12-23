package e2e

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/e2etest"
)

// The fixture is an aws root module, whose provider blocks (one aliased) set
// default_tags, and a child module without a provider block. The real tflint
// evaluates merge(), locals and unknown variables; {{ module_dir }} is computed per
// module.
func TestAwsTags(t *testing.T) {
	const rule = "metadata_aws_tags"
	issue := func(severity, msg, file string, line, col int) e2etest.Issue {
		return e2etest.Issue{Rule: rule, Severity: severity, Message: msg, File: file, Line: line, Column: col}
	}
	root := []e2etest.Issue{
		issue("error", `missing required tag "dir" = "."`, "main.tf", 13, 1),
		issue("error", `tag "project" is "Other", expected "MyProject"`, "main.tf", 19, 22),
		issue("warning", `unresolved required tag "dir" = ".": tags are not fully known without a plan`, "main.tf", 24, 10),
		issue("error", `tag "project" is "West", expected "MyProject"`, "main.tf", 43, 14),
		issue("error", `missing required tag "project" = "MyProject"`, "main.tf", 48, 10),
		issue("error", `tag "dir" is ".", expected "modules/child"`, "modules/child/main.tf", 6, 41),
	}

	t.Run("--recursive: the caller's defaults are unseen in the child module", func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/aws")
		want := append(root, issue("warning",
			`unresolved required tag "project" = "MyProject": the default_tags of provider "aws" are not visible in this module (unseen_provider_defaults = "unresolved")`,
			"modules/child/main.tf", 11, 10))
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})

	t.Run(`--recursive with unseen_provider_defaults = "none"`, func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/aws")
		writeConfig(t, repo, `
plugin "terraform" {
  enabled = false
}
plugin "metadata" {
  enabled                  = true
  unseen_provider_defaults = "none"
}
rule "metadata_aws_tags" {
  enabled  = true
  required = { project = "MyProject", dir = "{{ module_dir }}" }
  exclude  = ["aws_instance"]
}`)
		want := append(root, issue("error", `missing required tag "project" = "MyProject"`, "modules/child/main.tf", 11, 10))
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})
}
