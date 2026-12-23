package e2e

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/e2etest"
)

// The fixture uses ARM Types from the embedded list: resource groups and virtual
// networks can carry tags, subnets can't. The root module's provider blocks (one
// aliased) set default_tags; the child module has no provider block.
func TestAzapi(t *testing.T) {
	const rule = "metadata_azapi_tags"
	issue := func(severity, msg, file string, line, col int) e2etest.Issue {
		return e2etest.Issue{Rule: rule, Severity: severity, Message: msg, File: file, Line: line, Column: col}
	}
	root := []e2etest.Issue{
		issue("error", `tag "project" is "Other", expected "MyProject"`, "main.tf", 9, 22),
		issue("error", `tag "project" is "West", expected "MyProject"`, "main.tf", 34, 1),
		issue("warning", `unresolved required tag "project" = "MyProject": "type" is not known without a plan, so whether its ARM Type can carry tags is unknown`, "main.tf", 41, 1),
		issue("error", `missing required tag "project" = "MyProject"`, "main.tf", 57, 12),
	}

	t.Run("--recursive: the caller's defaults are unseen in the child module", func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/azapi")
		want := append(root, issue("warning",
			`unresolved required tag "project" = "MyProject": the default_tags of provider "azapi" are not visible in this module (unseen_provider_defaults = "unresolved")`,
			"modules/child/main.tf", 2, 1))
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})

	t.Run(`--recursive with unseen_provider_defaults = "none"`, func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/azapi")
		writeConfig(t, repo, `
plugin "terraform" {
  enabled = false
}
plugin "metadata" {
  enabled                  = true
  unseen_provider_defaults = "none"
}
rule "metadata_azapi_tags" {
  enabled  = true
  required = { project = "MyProject" }
}`)
		want := append(root, issue("error", `missing tags: required tag "project" = "MyProject"`, "modules/child/main.tf", 2, 1))
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})
}
