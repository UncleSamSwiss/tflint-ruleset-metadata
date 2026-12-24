package core

import (
	"fmt"
	"reflect"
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

// ruleConfig is the HCL shape of the options only a `rule "metadata_..." { ... }`
// block takes. New per-rule options are added here and validated in parseConfig.
type ruleConfig struct {
	Required   map[string]string `hclext:"required,optional"`
	Severity   string            `hclext:"severity,optional"`
	Unresolved string            `hclext:"unresolved,optional"`
	Exclude    []string          `hclext:"exclude,optional"`
	// ExcludeARMTypes is nil when the attribute is absent, so that other rules can
	// reject it even when it is set to [].
	ExcludeARMTypes *[]string `hclext:"exclude_arm_types,optional"`
}

// layeredConfig is the HCL shape of the layered options: set in the plugin block
// `plugin "metadata" { ... }`, and overridable in each rule block. A new layered
// option is added here, to PluginSettings, and validated in PluginSettings.override.
type layeredConfig struct {
	BaseDir                string `hclext:"base_dir,optional"`
	OutsideBaseDir         string `hclext:"outside_base_dir,optional"`
	UnseenProviderDefaults string `hclext:"unseen_provider_defaults,optional"`
}

// PluginSettings are the validated plugin-block options. Rules can override each one.
type PluginSettings struct {
	// BaseDir is relative to the Repo Root, or absolute. Empty means the Repo Root.
	BaseDir        string
	OutsideBaseDir OutsideBaseDir
	// UnseenProviderDefaults is what rules with Provider Defaults assume when the
	// provider block a resource uses isn't in the linted module.
	UnseenProviderDefaults UnseenProviderDefaults
}

// DefaultPluginSettings apply when the plugin block sets nothing.
var DefaultPluginSettings = PluginSettings{OutsideBaseDir: OutsideSkip, UnseenProviderDefaults: UnseenUnresolved}

// override returns s with the options that are set (non-empty) replaced.
func (s PluginSettings) override(raw layeredConfig) (PluginSettings, error) {
	if raw.BaseDir != "" {
		s.BaseDir = raw.BaseDir
	}
	if raw.OutsideBaseDir != "" {
		v, err := parseOutsideBaseDir(raw.OutsideBaseDir)
		if err != nil {
			return s, err
		}
		s.OutsideBaseDir = v
	}
	if raw.UnseenProviderDefaults != "" {
		v, err := parseUnseenProviderDefaults(raw.UnseenProviderDefaults)
		if err != nil {
			return s, err
		}
		s.UnseenProviderDefaults = v
	}
	return s, nil
}

// UnresolvedPolicy is what a rule does with Unresolved entries (ADR-0001).
type UnresolvedPolicy string

const (
	UnresolvedWarning UnresolvedPolicy = "warning"
	UnresolvedError   UnresolvedPolicy = "error"
	UnresolvedIgnore  UnresolvedPolicy = "ignore"
)

// Severity returns the severity Unresolved entries are reported at, and false if
// they aren't reported.
func (p UnresolvedPolicy) Severity() (tflint.Severity, bool) {
	switch p {
	case UnresolvedError:
		return tflint.ERROR, true
	case UnresolvedIgnore:
		return 0, false
	default:
		return tflint.WARNING, true
	}
}

func parseUnresolvedPolicy(s string) (UnresolvedPolicy, error) {
	switch p := UnresolvedPolicy(s); p {
	case "":
		return UnresolvedWarning, nil
	case UnresolvedWarning, UnresolvedError, UnresolvedIgnore:
		return p, nil
	default:
		return "", fmt.Errorf(`"unresolved": must be %q, %q or %q, got %q`, UnresolvedWarning, UnresolvedIgnore, UnresolvedError, s)
	}
}

// Settings is the validated configuration of one rule.
type Settings struct {
	// Required lists the Required Entries, sorted by key.
	Required []Entry
	// Severity is used for Violations.
	Severity tflint.Severity
	// OnUnresolved is what happens to Unresolved entries.
	OnUnresolved UnresolvedPolicy
	// Exclude lists the Excluded Types, as configured. The rule validates them against
	// its Supported Types.
	Exclude []string
	// ExcludeARMTypes lists the ARM Types to skip, as configured; nil if the option
	// isn't set. Only rules whose adapter is an ARMTypesAdapter accept the option, even
	// when empty; the adapter validates the entries.
	ExcludeARMTypes *[]string
	// PluginSettings are the plugin-block options, overridden by the rule's own.
	PluginSettings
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
	var layered layeredConfig
	if err := decodeRuleConfig(runner, ruleName, &raw, &layered); err != nil {
		return nil, fmt.Errorf("%s: %w", ruleName, err)
	}
	s, err := parseConfig(raw, layered, plugin)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ruleName, err)
	}
	return s, nil
}

// decodeRuleConfig decodes the rule block into targets (pointers to structs with
// hclext tags) at once. A rule block must be decoded against all of its options in
// one go, as unknown arguments are an error, so the targets' fields are combined
// into one struct type.
func decodeRuleConfig(runner tflint.Runner, ruleName string, targets ...any) error {
	var fields []reflect.StructField
	for i, target := range targets {
		t := reflect.TypeOf(target).Elem()
		for j := range t.NumField() {
			f := t.Field(j)
			f.Name = fmt.Sprintf("T%d%s", i, f.Name) // unique across targets
			f.Index, f.Offset = nil, 0
			fields = append(fields, f)
		}
	}
	combined := reflect.New(reflect.StructOf(fields))
	if err := runner.DecodeRuleConfig(ruleName, combined.Interface()); err != nil {
		return err
	}
	k := 0
	for _, target := range targets {
		v := reflect.ValueOf(target).Elem()
		for j := range v.NumField() {
			v.Field(j).Set(combined.Elem().Field(k))
			k++
		}
	}
	return nil
}

func parseConfig(raw ruleConfig, layered layeredConfig, plugin PluginSettings) (*Settings, error) {
	if len(raw.Required) == 0 {
		return nil, fmt.Errorf(`"required" must contain at least one entry`)
	}
	s := &Settings{}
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
	s.ExcludeARMTypes = raw.ExcludeARMTypes

	if s.OnUnresolved, err = parseUnresolvedPolicy(raw.Unresolved); err != nil {
		return nil, err
	}
	if s.PluginSettings, err = plugin.override(layered); err != nil {
		return nil, err
	}
	return s, nil
}

func parsePluginConfig(raw layeredConfig) (PluginSettings, error) {
	return DefaultPluginSettings.override(raw)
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
