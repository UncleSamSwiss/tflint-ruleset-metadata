package e2e

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/e2etest"
)

// The fixture is an aws root module and a child module. The real tflint evaluates
// merge(), locals and unknown variables; {{ module_dir }} is computed per module.
func TestAwsTags(t *testing.T) {
	repo := e2etest.Repo(t, "testdata/e2e/aws")
	const rule = "metadata_aws_tags"
	issue := func(severity, msg, file string, line, col int) e2etest.Issue {
		return e2etest.Issue{Rule: rule, Severity: severity, Message: msg, File: file, Line: line, Column: col}
	}
	const unknown = "tags are not fully known without a plan"
	want := []e2etest.Issue{
		issue("error", `missing tags: required tag "dir" = "."`, "main.tf", 13, 1),
		issue("error", `missing tags: required tag "project" = "MyProject"`, "main.tf", 13, 1),
		issue("error", `tag "project" is "Other", expected "MyProject"`, "main.tf", 19, 22),
		issue("warning", `unresolved required tag "dir" = ".": `+unknown, "main.tf", 24, 10),
		issue("warning", `unresolved required tag "project" = "MyProject": `+unknown, "main.tf", 24, 10),
		issue("error", `tag "dir" is ".", expected "modules/child"`, "modules/child/main.tf", 6, 41),
	}

	t.Run("--recursive", func(t *testing.T) {
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})
}
