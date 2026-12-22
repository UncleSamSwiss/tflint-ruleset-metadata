package core

import (
	"fmt"
	"regexp"
	"sort"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

// WildcardValue as the whole expected value means: the key must be present, with any value.
const WildcardValue = "*"

// ruleConfig is the HCL shape of a `rule "metadata_..." { ... }` block.
// New per-rule options (base_dir, outside_base_dir) are added here
// and validated in parseConfig.
type ruleConfig struct {
	Required   map[string]string `hclext:"required,optional"`
	Severity   string            `hclext:"severity,optional"`
	Unresolved string            `hclext:"unresolved,optional"`
	Exclude    []string          `hclext:"exclude,optional"`
}

// Settings is the validated configuration of one rule.
type Settings struct {
	// Required lists the Required Entries, sorted by key.
	Required []Entry
	// Severity is used for Violations.
	Severity tflint.Severity
	// Unresolved is the severity of Unresolved entries, unless IgnoreUnresolved (ADR-0001).
	Unresolved       tflint.Severity
	IgnoreUnresolved bool
	// Exclude lists the Excluded Types, as configured. The rule validates them against
	// its Supported Types.
	Exclude []string
}

// Entry is a Required Entry.
type Entry struct {
	Key string
	// Expected is the expected value as configured, possibly containing Placeholders,
	// or WildcardValue.
	Expected string
}

// IsWildcard reports whether the entry accepts any value.
func (e Entry) IsWildcard() bool { return e.Expected == WildcardValue }

var placeholderPattern = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)

// supportedPlaceholders lists the Placeholders that can be used in expected values.
// TODO(#6): add "module_dir" and resolve it before matching.
var supportedPlaceholders = map[string]bool{}

// knownPlaceholders are recognised but not usable yet.
var knownPlaceholders = map[string]bool{"module_dir": true}

func loadSettings(runner tflint.Runner, ruleName string) (*Settings, error) {
	var raw ruleConfig
	if err := runner.DecodeRuleConfig(ruleName, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", ruleName, err)
	}
	s, err := parseConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ruleName, err)
	}
	return s, nil
}

func parseConfig(raw ruleConfig) (*Settings, error) {
	if len(raw.Required) == 0 {
		return nil, fmt.Errorf(`"required" must contain at least one entry`)
	}
	s := &Settings{}
	for key, expected := range raw.Required {
		for _, m := range placeholderPattern.FindAllStringSubmatch(expected, -1) {
			name := m[1]
			switch {
			case supportedPlaceholders[name]:
			case knownPlaceholders[name]:
				return nil, fmt.Errorf("required entry %q: placeholder {{ %s }} is not supported yet", key, name)
			default:
				return nil, fmt.Errorf("required entry %q: unknown placeholder {{ %s }}", key, name)
			}
		}
		s.Required = append(s.Required, Entry{Key: key, Expected: expected})
	}
	sort.Slice(s.Required, func(i, j int) bool { return s.Required[i].Key < s.Required[j].Key })

	sev, err := parseSeverity(raw.Severity, tflint.ERROR)
	if err != nil {
		return nil, fmt.Errorf(`"severity": %w`, err)
	}
	s.Severity = sev
	s.Exclude = raw.Exclude

	switch raw.Unresolved {
	case "", "warning":
		s.Unresolved = tflint.WARNING
	case "error":
		s.Unresolved = tflint.ERROR
	case "ignore":
		s.IgnoreUnresolved = true
	default:
		return nil, fmt.Errorf(`"unresolved": must be "warning", "ignore" or "error", got %q`, raw.Unresolved)
	}
	return s, nil
}

func parseSeverity(s string, def tflint.Severity) (tflint.Severity, error) {
	switch s {
	case "":
		return def, nil
	case "error":
		return tflint.ERROR, nil
	case "warning":
		return tflint.WARNING, nil
	case "notice":
		return tflint.NOTICE, nil
	default:
		return def, fmt.Errorf(`must be "error", "warning" or "notice", got %q`, s)
	}
}
