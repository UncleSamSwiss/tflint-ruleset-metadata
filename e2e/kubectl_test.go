package e2e

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/e2etest"
)

// The fixture has one module per kubectl provider (alekc/kubectl, gavinbunney/kubectl);
// both name their resource kubectl_manifest. It runs the real tflint, so yamlencode()
// and unknown variables are evaluated by tflint itself.
func TestKubectl(t *testing.T) {
	repo := e2etest.Repo(t, "testdata/e2e/kubectl")
	const (
		annotations = "metadata_kubectl_annotations"
		labels      = "metadata_kubectl_labels"
		invalidYAML = `yaml_body is not valid YAML: yaml: line 1: did not find expected ',' or ']'`
		twoDocs     = `yaml_body has 2 non-empty YAML documents: a kubectl_manifest must contain exactly one`
	)
	issue := func(rule, severity, msg, file string, line, col int) e2etest.Issue {
		return e2etest.Issue{Rule: rule, Severity: severity, Message: msg, File: file, Line: line, Column: col}
	}
	alekc, gavin := "alekc/main.tf", "gavinbunney/main.tf"
	want := []e2etest.Issue{
		// yamlencode with an unknown field: still checked per entry, at the values.
		issue(annotations, "error", `annotation "example.com/dir" is "wrong", expected "alekc"`, alekc, 34, 43),
		issue(labels, "error", `unresolved required label "team" = "platform": its value is not known without a plan`, alekc, 35, 30),
		// Two non-empty documents: one Violation per enabled kubectl rule.
		issue(annotations, "error", twoDocs, alekc, 41, 15),
		issue(labels, "error", twoDocs, alekc, 41, 15),
		// Invalid YAML: Unresolved, at each rule's `unresolved` severity.
		issue(annotations, "warning", `unresolved required annotation "example.com/dir" = "alekc": `+invalidYAML, alekc, 49, 15),
		issue(labels, "error", `unresolved required label "team" = "platform": `+invalidYAML, alekc, 49, 15),
		// Heredoc YAML.
		issue(annotations, "error", `annotation "example.com/dir" is "wrong", expected "gavinbunney"`, gavin, 19, 15),
		issue(labels, "error", `missing required label "team" = "platform"`, gavin, 19, 15),
	}

	t.Run("--recursive", func(t *testing.T) {
		e2etest.AssertIssues(t, want, e2etest.Run(t, repo, "", "--recursive"))
	})
	t.Run("plain run in each module", func(t *testing.T) {
		got := e2etest.Run(t, repo, "alekc")
		got = append(got, e2etest.Run(t, repo, "gavinbunney")...)
		e2etest.AssertIssues(t, want, got)
	})
}
