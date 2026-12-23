package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/e2etest"
)

const (
	annotations = "metadata_kubernetes_annotations"
	labels      = "metadata_kubernetes_labels"
)

// The two kubernetes rules are enabled, given a severity and ignored independently.
// In the fixture, annotations are Violations at "warning" (Unresolved at the default
// "warning"); labels are Violations at "notice" (shown as "info" in tflint's JSON)
// and Unresolved at "error". Each `tflint-ignore` names one rule only, so the other
// rule's issue on the same resource line is still reported.
func TestKubernetesRules(t *testing.T) {
	annotationIssues := []e2etest.Issue{
		issue(annotations, "warning", `missing metadata.annotations: required annotation "example.com/project" = "MyProject"`, 9, 1),
		issue(annotations, "warning", `annotation "example.com/project" is "Other", expected "MyProject"`, 19, 45),
		issue(annotations, "warning", `annotation "example.com/project" is "Other", expected "MyProject"`, 33, 21),
		issue(annotations, "warning", `unresolved required annotation "example.com/project" = "MyProject": metadata.annotations are not fully known without a plan`, 44, 14),
	}
	labelIssues := []e2etest.Issue{
		issue(labels, "info", `missing metadata.labels: required label "dir" = "."`, 9, 1),
		issue(labels, "info", `missing metadata.labels: required label "project" = "MyProject"`, 9, 1),
		issue(labels, "info", `missing metadata.labels: required label "dir" = "."`, 24, 1),
		issue(labels, "info", `missing metadata.labels: required label "project" = "MyProject"`, 24, 1),
		issue(labels, "info", `label "dir" is "wrong", expected "."`, 34, 52),
		issue(labels, "error", `unresolved required label "dir" = ".": metadata.labels are not fully known without a plan`, 44, 14),
		issue(labels, "error", `unresolved required label "project" = "MyProject": metadata.labels are not fully known without a plan`, 44, 14),
	}

	t.Run("both enabled", func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/kubernetes")
		e2etest.AssertIssues(t, append(append([]e2etest.Issue(nil), annotationIssues...), labelIssues...), e2etest.Run(t, repo, ""))
	})

	t.Run("only labels enabled", func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/kubernetes")
		writeConfig(t, repo, `
plugin "terraform" {
  enabled = false
}
plugin "metadata" {
  enabled = true
}
rule "metadata_kubernetes_labels" {
  enabled    = true
  required   = { project = "MyProject", dir = "{{ module_dir }}" }
  severity   = "notice"
  unresolved = "error"
}`)
		e2etest.AssertIssues(t, labelIssues, e2etest.Run(t, repo, ""))
	})

	t.Run("only annotations enabled", func(t *testing.T) {
		repo := e2etest.Repo(t, "testdata/e2e/kubernetes")
		writeConfig(t, repo, `
plugin "terraform" {
  enabled = false
}
plugin "metadata" {
  enabled = true
}
rule "metadata_kubernetes_annotations" {
  enabled  = true
  required = { "example.com/project" = "MyProject" }
  severity = "warning"
}
rule "metadata_kubernetes_labels" {
  enabled = false
}`)
		e2etest.AssertIssues(t, annotationIssues, e2etest.Run(t, repo, ""))
	})
}

func issue(rule, severity, msg string, line, col int) e2etest.Issue {
	return e2etest.Issue{Rule: rule, Severity: severity, Message: msg, File: "main.tf", Line: line, Column: col}
}

func writeConfig(t *testing.T, repo, config string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, ".tflint.hcl"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
}
