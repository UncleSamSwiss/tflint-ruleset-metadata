package core

import (
	"fmt"

	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

// Rule is a TFLint rule built from an Adapter. All metadata rules are off by default.
type Rule struct {
	tflint.DefaultRule
	adapter Adapter
}

// NewRule wraps an Adapter into a TFLint rule.
func NewRule(a Adapter) *Rule { return &Rule{adapter: a} }

func (r *Rule) Name() string              { return r.adapter.RuleName() }
func (r *Rule) Enabled() bool             { return false }
func (r *Rule) Severity() tflint.Severity { return tflint.ERROR }
func (r *Rule) Link() string {
	return "https://github.com/UncleSamSwiss/tflint-ruleset-metadata#" + r.adapter.RuleName()
}

// Check runs the rule against the module being linted.
func (r *Rule) Check(runner tflint.Runner) error {
	settings, err := loadSettings(runner, r.Name())
	if err != nil {
		return err
	}

	checked, err := r.checkedTypes(settings)
	if err != nil {
		return err
	}
	supported := map[string]bool{}
	for _, t := range checked {
		supported[t] = true
	}

	// One request for all resources. ExpandModeNone reports count/for_each resources
	// once per block instead of once per instance. Only `resource` blocks of the
	// module itself are returned: data sources and module calls are not checked.
	content, err := runner.GetModuleContent(&hclext.BodySchema{
		Blocks: []hclext.BlockSchema{{
			Type:       "resource",
			LabelNames: []string{"type", "name"},
			Body:       r.adapter.Schema(),
		}},
	}, &tflint.GetModuleContentOption{ExpandMode: tflint.ExpandModeNone})
	if err != nil {
		return err
	}

	for _, resource := range content.Blocks {
		if !supported[resource.Labels[0]] {
			continue
		}
		md, err := r.adapter.Extract(runner, resource)
		if err != nil {
			return err
		}
		for _, f := range Match(r.adapter.Kind(), settings.Required, md, resource.DefRange) {
			var sev tflint.Severity
			switch {
			case f.Outcome == Violation:
				sev = settings.Severity
			case f.Outcome == Unresolved && !settings.IgnoreUnresolved:
				sev = settings.Unresolved
			default:
				continue
			}
			if err := runner.EmitIssue(r.withSeverity(sev), f.Message, f.Range); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkedTypes returns the resource types this rule checks: its Supported Types
// minus the Excluded Types. Excluding a type that isn't Supported is a config error,
// which catches typos and types that can't carry the Metadata Kind.
func (r *Rule) checkedTypes(s *Settings) ([]string, error) {
	supported := r.adapter.SupportedTypes()
	isSupported := make(map[string]bool, len(supported))
	for _, t := range supported {
		isSupported[t] = true
	}
	excluded := map[string]bool{}
	for _, t := range s.Exclude {
		if !isSupported[t] {
			return nil, fmt.Errorf(`%s: "exclude": %q is not a Supported Type of this rule`, r.Name(), t)
		}
		excluded[t] = true
	}
	var types []string
	for _, t := range supported {
		if !excluded[t] {
			types = append(types, t)
		}
	}
	return types, nil
}

// withSeverity returns the rule as seen by TFLint, but with the given severity.
// TFLint takes each issue's severity from the rule passed to EmitIssue (ADR-0001).
func (r *Rule) withSeverity(s tflint.Severity) tflint.Rule {
	return &severityRule{Rule: r, severity: s}
}

type severityRule struct {
	*Rule
	severity tflint.Severity
}

func (r *severityRule) Severity() tflint.Severity { return r.severity }
