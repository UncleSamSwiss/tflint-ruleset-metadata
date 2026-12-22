package core

import "github.com/terraform-linters/tflint-plugin-sdk/tflint"

// RuleSetName is the plugin name used in `plugin "metadata" { ... }`.
const RuleSetName = "metadata"

// NewRuleSet builds the plugin's rule set from the given rules.
//
// TODO(#6): plugin-block options (base_dir, outside_base_dir) need a custom RuleSet
// that embeds tflint.BuiltinRuleSet and overrides ConfigSchema/ApplyConfig.
func NewRuleSet(version string, rules ...tflint.Rule) tflint.RuleSet {
	return &tflint.BuiltinRuleSet{
		Name:    RuleSetName,
		Version: version,
		Rules:   rules,
	}
}
