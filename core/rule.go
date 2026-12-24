package core

import (
	"fmt"
	"path/filepath"

	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

// Rule is a TFLint rule built from an Adapter. All metadata rules are off by default.
type Rule struct {
	tflint.DefaultRule
	adapter Adapter
	locate  ModuleLocator
	// plugin holds the plugin-block options, shared by the RuleSet. nil means defaults.
	plugin *PluginSettings
}

// NewRule wraps an Adapter into a TFLint rule.
func NewRule(a Adapter) *Rule { return &Rule{adapter: a, locate: DefaultModuleLocator} }

// WithModuleLocator replaces how the rule finds the directory of the module being
// linted. It is meant for tests, and returns the rule itself.
func (r *Rule) WithModuleLocator(l ModuleLocator) *Rule {
	r.locate = l
	return r
}

func (r *Rule) Name() string              { return r.adapter.RuleName() }
func (r *Rule) Enabled() bool             { return false }
func (r *Rule) Severity() tflint.Severity { return tflint.ERROR }
func (r *Rule) Link() string {
	return "https://github.com/UncleSamSwiss/tflint-ruleset-metadata#" + r.adapter.RuleName()
}

func (r *Rule) pluginSettings() PluginSettings {
	if r.plugin == nil {
		return DefaultPluginSettings
	}
	return *r.plugin
}

// Check runs the rule against the module being linted.
func (r *Rule) Check(runner tflint.Runner) error {
	settings, err := loadSettings(runner, r.Name(), r.pluginSettings())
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
	adapter, err := r.adapterFor(settings)
	if err != nil {
		return err
	}

	// One request for all resources. ExpandModeNone reports count/for_each resources
	// once per block instead of once per instance. Only `resource` blocks of the
	// module itself are returned: data sources and module calls are not checked.
	schema := adapter.Schema()
	var defaults *providerDefaults
	if da, ok := adapter.(DefaultsAdapter); ok {
		schema = withProviderArgument(schema)
		if defaults, err = newProviderDefaults(runner, adapter.Kind(), da.ProviderDefaults(), settings.UnseenProviderDefaults); err != nil {
			return err
		}
	}
	content, err := runner.GetModuleContent(&hclext.BodySchema{
		Blocks: []hclext.BlockSchema{{
			Type:       "resource",
			LabelNames: []string{"type", "name"},
			Body:       schema,
		}},
	}, &tflint.GetModuleContentOption{ExpandMode: tflint.ExpandModeNone})
	if err != nil {
		return err
	}

	resolver := &entryResolver{rule: r, runner: runner, settings: settings, cache: map[string]moduleLocation{}}
	for _, resource := range content.Blocks {
		if !supported[resource.Labels[0]] {
			continue
		}
		required, err := resolver.resolve(resource)
		if err != nil {
			return fmt.Errorf("%s: %w", r.Name(), err)
		}
		md, err := adapter.Extract(runner, resource)
		if err != nil {
			return err
		}
		if defaults != nil {
			if md, err = defaults.apply(resource, md); err != nil {
				return err
			}
		}
		for _, f := range Match(adapter.Kind(), required, md, resource.DefRange) {
			var sev tflint.Severity
			switch f.Outcome {
			case Violation:
				sev = settings.Severity
			case Unresolved:
				var report bool
				if sev, report = settings.OnUnresolved.Severity(); !report {
					continue
				}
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

// entryResolver resolves {{ module_dir }} in the Required Entries for each resource.
type entryResolver struct {
	rule     *Rule
	runner   tflint.Runner
	settings *Settings
	cache    map[string]moduleLocation // by resource file name
}

// resolve returns the Required Entries to match against resource, with
// {{ module_dir }} resolved. For an Outside Module, entries using it are matched as
// Wildcard Values (outside_base_dir = "skip"), or dropped after reporting one issue
// at the resource (outside_base_dir = "error").
func (er *entryResolver) resolve(resource *hclext.Block) ([]Entry, error) {
	if !er.settings.usesModuleDir() {
		return er.settings.Required, nil
	}
	loc, err := er.location(resource.DefRange.Filename)
	if err != nil {
		return nil, err
	}
	var required, outside []Entry
	for _, e := range er.settings.Required {
		switch {
		case !e.UsesModuleDir():
			required = append(required, e)
		case loc.inside:
			required = append(required, e.withModuleDir(loc.dir))
		case er.settings.OutsideBaseDir == OutsideError:
			outside = append(outside, e)
		default:
			required = append(required, Entry{Key: e.Key, Expected: WildcardValue})
		}
	}
	if len(outside) > 0 {
		msg := fmt.Sprintf("module is outside base_dir %q: cannot resolve {{ %s }} for %s %s",
			filepath.ToSlash(loc.baseDir), ModuleDirPlaceholder, er.rule.adapter.Kind().Singular, quotedKeys(outside))
		if err := er.runner.EmitIssue(er.rule.withSeverity(er.settings.Severity), msg, resource.DefRange); err != nil {
			return nil, err
		}
	}
	return required, nil
}

func (er *entryResolver) location(filename string) (moduleLocation, error) {
	if loc, ok := er.cache[filename]; ok {
		return loc, nil
	}
	moduleDir, err := er.rule.locate(er.runner, filename)
	if err != nil {
		return moduleLocation{}, err
	}
	loc, err := locateModule(er.settings.BaseDir, moduleDir)
	if err != nil {
		return moduleLocation{}, err
	}
	er.cache[filename] = loc
	return loc, nil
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

// adapterFor returns the adapter that reads the resources, with the configured ARM
// Types excluded. TFLint hands every rule the same options, so a rule without ARM
// Types must reject `exclude_arm_types` itself.
func (r *Rule) adapterFor(s *Settings) (Adapter, error) {
	if s.ExcludeARMTypes == nil {
		return r.adapter, nil
	}
	a, ok := r.adapter.(ARMTypesAdapter)
	if !ok {
		return nil, fmt.Errorf(`%s: "exclude_arm_types": this rule has no ARM Types`, r.Name())
	}
	excluding, err := a.ExcludeARMTypes(*s.ExcludeARMTypes)
	if err != nil {
		return nil, fmt.Errorf(`%s: "exclude_arm_types": %w`, r.Name(), err)
	}
	return excluding, nil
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
