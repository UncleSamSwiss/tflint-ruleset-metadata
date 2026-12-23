package e2e

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/e2etest"
)

// The fixture uses ARM Types from the embedded list: resource groups and virtual
// networks can carry tags, subnets can't.
func TestAzapi(t *testing.T) {
	repo := e2etest.Repo(t, "testdata/e2e/azapi")
	const rule = "metadata_azapi_tags"
	issue := func(severity, msg string, line, col int) e2etest.Issue {
		return e2etest.Issue{Rule: rule, Severity: severity, Message: msg, File: "main.tf", Line: line, Column: col}
	}
	want := []e2etest.Issue{
		issue("error", `tag "project" is "Other", expected "MyProject"`, 9, 22),
		issue("error", `missing tags: required tag "project" = "MyProject"`, 33, 1),
		issue("warning", `unresolved required tag "project" = "MyProject": "type" is not known without a plan, so whether its ARM Type can carry tags is unknown`, 39, 1),
	}

	e2etest.AssertIssues(t, want, e2etest.Run(t, repo, ""))
}
