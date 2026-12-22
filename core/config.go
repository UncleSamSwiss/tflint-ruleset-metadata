package core

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

// WildcardValue as the whole expected value means: the key must be present, with any value.
const WildcardValue = "*"

// OutsideBaseDir is what a rule does with Outside Modules.
type OutsideBaseDir string

const (
	// OutsideSkip checks everything but the values that use {{ module_dir }}; their
	// keys must still be present.
	OutsideSkip OutsideBaseDir = "skip"
	// OutsideError reports one issue per resource that has a Required Entry using
	// {{ module_dir }}.
	OutsideError OutsideBaseDir = "error"
)

// ruleConfig is the HCL shape of a `rule "metadata_..." { ... }` block.
// New per-rule options are added here and validated in parseConfig.
type ruleConfig struct {
	Required       map[string]string `hclext:"required,optional"`
	Severity       string            `hclext:"severity,optional"`
	Unresolved     string            `hclext:"unresolved,optional"`
	Exclude        []string          `hclext:"exclude,optional"`
	BaseDir        string            `hclext:"base_dir,optional"`
	OutsideBaseDir string            `hclext:"outside_base_dir,optional"`
}

// pluginConfig is the HCL shape of the plugin's own options in `plugin "metadata" { ... }`.
type pluginConfig struct {
	BaseDir        string `hclext:"base_dir,optional"`
	OutsideBaseDir string `hclext:"outside_base_dir,optional"`
}

// PluginSettings are the validated plugin-block options. Rules can override each one.
type PluginSettings struct {
	// BaseDir is relative to the Repo Root, or absolute. Empty means the Repo Root.
	BaseDir        string
	OutsideBaseDir OutsideBaseDir
}

// DefaultPluginSettings apply when the plugin block sets nothing.
var DefaultPluginSettings = PluginSettings{OutsideBaseDir: OutsideSkip}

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
	// BaseDir is relative to the Repo Root, or absolute. Empty means the Repo Root.
	BaseDir        string
	OutsideBaseDir OutsideBaseDir
}

// usesModuleDir reports whether any Required Entry uses {{ module_dir }}.
func (s *Settings) usesModuleDir() bool {
	for _, e := range s.Required {
		if e.UsesModuleDir() {
			return true
		}
	}
	return false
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

// UsesModuleDir reports whether the expected value contains {{ module_dir }}.
func (e Entry) UsesModuleDir() bool {
	for _, m := range placeholderPattern.FindAllStringSubmatch(e.Expected, -1) {
		if m[1] == ModuleDirPlaceholder {
			return true
		}
	}
	return false
}

// withModuleDir returns the entry with {{ module_dir }} replaced by dir (a plain token swap).
func (e Entry) withModuleDir(dir string) Entry {
	e.Expected = placeholderPattern.ReplaceAllStringFunc(e.Expected, func(m string) string {
		if placeholderPattern.FindStringSubmatch(m)[1] == ModuleDirPlaceholder {
			return dir
		}
		return m
	})
	return e
}

var placeholderPattern = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)

// supportedPlaceholders lists the Placeholders that can be used in expected values.
var supportedPlaceholders = map[string]bool{ModuleDirPlaceholder: true}

func loadSettings(runner tflint.Runner, ruleName string, plugin PluginSettings) (*Settings, error) {
	var raw ruleConfig
	if err := runner.DecodeRuleConfig(ruleName, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", ruleName, err)
	}
	s, err := parseConfig(raw, plugin)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ruleName, err)
	}
	return s, nil
}

func parseConfig(raw ruleConfig, plugin PluginSettings) (*Settings, error) {
	if len(raw.Required) == 0 {
		return nil, fmt.Errorf(`"required" must contain at least one entry`)
	}
	s := &Settings{BaseDir: plugin.BaseDir, OutsideBaseDir: plugin.OutsideBaseDir}
	for key, expected := range raw.Required {
		for _, m := range placeholderPattern.FindAllStringSubmatch(expected, -1) {
			if name := m[1]; !supportedPlaceholders[name] {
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

	if raw.BaseDir != "" {
		s.BaseDir = raw.BaseDir
	}
	if raw.OutsideBaseDir != "" {
		if s.OutsideBaseDir, err = parseOutsideBaseDir(raw.OutsideBaseDir); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func parsePluginConfig(raw pluginConfig) (PluginSettings, error) {
	s := DefaultPluginSettings
	s.BaseDir = raw.BaseDir
	if raw.OutsideBaseDir != "" {
		var err error
		if s.OutsideBaseDir, err = parseOutsideBaseDir(raw.OutsideBaseDir); err != nil {
			return s, err
		}
	}
	return s, nil
}

func parseOutsideBaseDir(s string) (OutsideBaseDir, error) {
	switch v := OutsideBaseDir(s); v {
	case OutsideSkip, OutsideError:
		return v, nil
	default:
		return "", fmt.Errorf(`"outside_base_dir": must be %q or %q, got %q`, OutsideSkip, OutsideError, s)
	}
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

// quotedKeys formats entry keys for messages: "a", "b".
func quotedKeys(entries []Entry) string {
	keys := make([]string, len(entries))
	for i, e := range entries {
		keys[i] = fmt.Sprintf("%q", e.Key)
	}
	return strings.Join(keys, ", ")
}
