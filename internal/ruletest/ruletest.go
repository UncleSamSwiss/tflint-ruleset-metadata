// Package ruletest holds test helpers shared by the rule tests of every adapter.
package ruletest

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/helper"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

// Issue is an emitted issue reduced to what the tests care about.
// Unlike helper.AssertIssues, it includes the severity, which this plugin sets per issue (ADR-0001).
type Issue struct {
	Rule     string
	Severity tflint.Severity
	Message  string
	Range    hcl.Range
}

func (i Issue) String() string {
	return fmt.Sprintf("%s [%s] %s @ %s:%d,%d-%d,%d", i.Rule, i.Severity, i.Message,
		i.Range.Filename, i.Range.Start.Line, i.Range.Start.Column, i.Range.End.Line, i.Range.End.Column)
}

// Run runs rule against files (which may contain a ".tflint.hcl" config) and returns the emitted issues.
func Run(t *testing.T, rule tflint.Rule, files map[string]string) ([]Issue, error) {
	t.Helper()
	runner := helper.TestRunner(t, files)
	err := rule.Check(runner)
	got := make([]Issue, 0, len(runner.Issues))
	for _, i := range runner.Issues {
		got = append(got, Issue{
			Rule:     i.Rule.Name(),
			Severity: i.Rule.Severity(),
			Message:  i.Message,
			Range:    hcl.Range{Filename: i.Range.Filename, Start: lc(i.Range.Start), End: lc(i.Range.End)},
		})
	}
	return got, err
}

// ApplyPluginConfig applies body, the contents of a `plugin "metadata" { ... }` block
// (only the plugin's own options), to rs, as tflint does before running the rules.
func ApplyPluginConfig(t *testing.T, rs tflint.RuleSet, body string) {
	t.Helper()
	if err := TryApplyPluginConfig(t, rs, body); err != nil {
		t.Fatal(err)
	}
}

// TryApplyPluginConfig is ApplyPluginConfig, but returns the error of ApplyConfig.
func TryApplyPluginConfig(t *testing.T, rs tflint.RuleSet, body string) error {
	t.Helper()
	file, diags := hclparse.NewParser().ParseHCL([]byte(body), ".tflint.hcl")
	if diags.HasErrors() {
		t.Fatal(diags)
	}
	content, diags := hclext.Content(file.Body, rs.ConfigSchema())
	if diags.HasErrors() {
		t.Fatal(diags)
	}
	return rs.ApplyConfig(content)
}

// AssertIssues fails the test unless got and want contain the same issues, in any order.
func AssertIssues(t *testing.T, want, got []Issue) {
	t.Helper()
	w, g := lines(want), lines(got)
	if w != g {
		t.Fatalf("issues differ\nwant:\n%s\ngot:\n%s", w, g)
	}
}

// Range builds a single-line range in main.tf.
func Range(line, startCol, endCol int) hcl.Range {
	return hcl.Range{
		Filename: "main.tf",
		Start:    hcl.Pos{Line: line, Column: startCol},
		End:      hcl.Pos{Line: line, Column: endCol},
	}
}

func lc(p hcl.Pos) hcl.Pos { return hcl.Pos{Line: p.Line, Column: p.Column} }

func lines(issues []Issue) string {
	s := make([]string, len(issues))
	for i, issue := range issues {
		s[i] = "  " + issue.String()
	}
	sort.Strings(s)
	return strings.Join(s, "\n")
}
