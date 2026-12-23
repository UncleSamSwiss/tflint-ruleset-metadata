package core

import (
	"fmt"

	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

// RuleSetName is the plugin name used in `plugin "metadata" { ... }`.
const RuleSetName = "metadata"

// RuleSet is the plugin's rule set. Besides the rules, it reads the plugin-block
// options (base_dir, outside_base_dir, unseen_provider_defaults) and shares them
// with every Rule.
type RuleSet struct {
	tflint.BuiltinRuleSet
	plugin *PluginSettings
}

// NewRuleSet builds the plugin's rule set from the given rules.
func NewRuleSet(version string, rules ...tflint.Rule) *RuleSet {
	plugin := DefaultPluginSettings
	rs := &RuleSet{
		BuiltinRuleSet: tflint.BuiltinRuleSet{Name: RuleSetName, Version: version, Rules: rules},
		plugin:         &plugin,
	}
	for _, rule := range rules {
		if r, ok := rule.(*Rule); ok {
			r.plugin = rs.plugin
		}
	}
	return rs
}

// ConfigSchema is the schema of the plugin's own options in the plugin block.
func (rs *RuleSet) ConfigSchema() *hclext.BodySchema {
	return hclext.ImpliedBodySchema(&layeredConfig{})
}

// ApplyConfig reads the plugin's own options from the plugin block.
func (rs *RuleSet) ApplyConfig(content *hclext.BodyContent) error {
	var raw layeredConfig
	if content != nil {
		if diags := hclext.DecodeBody(content, nil, &raw); diags.HasErrors() {
			return fmt.Errorf("plugin %q: %w", RuleSetName, diags)
		}
	}
	s, err := parsePluginConfig(raw)
	if err != nil {
		return fmt.Errorf("plugin %q: %w", RuleSetName, err)
	}
	*rs.plugin = s
	return nil
}
