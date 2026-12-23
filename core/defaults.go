package core

import (
	"fmt"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
)

// DefaultsAdapter is an Adapter whose provider can set Provider Defaults on the
// provider block (ADR-0005). The rule then judges each resource that receives them
// on its own Metadata combined with the defaults of the provider block it uses.
type DefaultsAdapter interface {
	Adapter
	ProviderDefaults() ProviderDefaults
}

// ProviderDefaults describes how a provider's Provider Defaults are found and applied.
type ProviderDefaults struct {
	// Name names the defaults in messages, e.g. "default_tags".
	Name string
	// Providers are the provider local names whose blocks hold these defaults, e.g.
	// "google" and "google-beta". A resource without a `provider` argument uses the
	// unaliased block named by its type's prefix (the part before the first "_"), if
	// that is one of Providers; so google-beta is only used through an explicit
	// `provider = google-beta`. A `provider` argument is followed whatever its name.
	Providers []string
	// Schema is the body schema requested for each provider block. It must cover
	// everything Read reads. The `alias` attribute is added by the rule.
	Schema *hclext.BodySchema
	// Read reads the defaults of one provider block, fetched with Schema. Missing
	// means the block sets none.
	Read func(runner tflint.Runner, provider *hclext.Block) (Metadata, error)
	// Receives reports whether a resource (one of the Supported Types, fetched with
	// the Adapter's Schema) receives the defaults. Others are judged on their own
	// Metadata only.
	Receives func(runner tflint.Runner, resource *hclext.Block) (bool, error)
	// Precedence is how the defaults combine with the resource's own Metadata.
	Precedence Precedence
}

// Precedence is how Provider Defaults combine with a resource's own Metadata.
type Precedence int

const (
	// PerKey: the resource's entry wins over a default with the same key (aws, google).
	PerKey Precedence = iota
	// WholeMap: the defaults are used only when the resource's Metadata is Missing (azapi).
	WholeMap
)

// UnseenProviderDefaults is what a rule assumes when the provider block a resource
// uses isn't in the linted module.
type UnseenProviderDefaults string

const (
	// UnseenUnresolved: the defaults could supply any key, so absent Required Entries
	// are Unresolved.
	UnseenUnresolved UnseenProviderDefaults = "unresolved"
	// UnseenNone: there are no defaults.
	UnseenNone UnseenProviderDefaults = "none"
)

func parseUnseenProviderDefaults(s string) (UnseenProviderDefaults, error) {
	switch v := UnseenProviderDefaults(s); v {
	case UnseenUnresolved, UnseenNone:
		return v, nil
	default:
		return "", fmt.Errorf(`"unseen_provider_defaults": must be %q or %q, got %q`, UnseenUnresolved, UnseenNone, s)
	}
}

// providerArgument is the resource meta-argument naming its provider block.
const providerArgument = "provider"

// withProviderArgument returns schema with the `provider` meta-argument added.
func withProviderArgument(schema *hclext.BodySchema) *hclext.BodySchema {
	s := &hclext.BodySchema{Mode: schema.Mode, Blocks: schema.Blocks}
	s.Attributes = append(append(s.Attributes, schema.Attributes...), hclext.AttributeSchema{Name: providerArgument})
	return s
}

// providerDefaults applies the Provider Defaults of one rule.
type providerDefaults struct {
	ProviderDefaults
	runner tflint.Runner
	kind   Kind
	unseen UnseenProviderDefaults
	// blocks are the module's provider blocks, by "name" or "name.alias".
	blocks map[string]*hclext.Block
	// cache holds the defaults read from each block, by the same key.
	cache map[string]Metadata
}

func newProviderDefaults(runner tflint.Runner, kind Kind, pd ProviderDefaults, unseen UnseenProviderDefaults) (*providerDefaults, error) {
	body := &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: "alias"}}}
	if pd.Schema != nil {
		body.Attributes = append(body.Attributes, pd.Schema.Attributes...)
		body.Blocks = pd.Schema.Blocks
	}
	content, err := runner.GetModuleContent(&hclext.BodySchema{
		Blocks: []hclext.BlockSchema{{Type: "provider", LabelNames: []string{"name"}, Body: body}},
	}, &tflint.GetModuleContentOption{ExpandMode: tflint.ExpandModeNone})
	if err != nil {
		return nil, err
	}
	d := &providerDefaults{ProviderDefaults: pd, runner: runner, kind: kind, unseen: unseen,
		blocks: map[string]*hclext.Block{}, cache: map[string]Metadata{}}
	for _, b := range content.Blocks {
		key := b.Labels[0]
		if attr, ok := b.Body.Attributes["alias"]; ok {
			v, diags := attr.Expr.Value(nil)
			if diags.HasErrors() || !v.IsKnown() || v.IsNull() || !v.Type().Equals(cty.String) {
				continue // Terraform requires a literal alias; it reports anything else itself.
			}
			key += "." + v.AsString()
		}
		d.blocks[key] = b
	}
	return d, nil
}

// providerOf returns the provider block key a resource uses, or "" if it uses none
// of Providers.
func (d *providerDefaults) providerOf(resource *hclext.Block) string {
	if attr, ok := resource.Body.Attributes[providerArgument]; ok {
		if t, diags := hcl.AbsTraversalForExpr(attr.Expr); !diags.HasErrors() {
			parts := []string{t.RootName()}
			for _, step := range t[1:] {
				if a, ok := step.(hcl.TraverseAttr); ok {
					parts = append(parts, a.Name)
				}
			}
			return strings.Join(parts, ".")
		}
		return ""
	}
	prefix, _, _ := strings.Cut(resource.Labels[0], "_")
	for _, p := range d.Providers {
		if p == prefix {
			return prefix
		}
	}
	return ""
}

// apply combines md, the resource's own Metadata, with the defaults it receives.
// A resource to Skip receives none.
func (d *providerDefaults) apply(resource *hclext.Block, md Metadata) (Metadata, error) {
	if md.Skip || md.Invalid != "" || (d.Precedence == WholeMap && !md.Missing) {
		return md, nil
	}
	receives, err := d.Receives(d.runner, resource)
	if err != nil || !receives {
		return md, err
	}
	key := d.providerOf(resource)
	if key == "" {
		return md, nil
	}
	block, seen := d.blocks[key]
	if !seen {
		if d.unseen == UnseenNone {
			return md, nil
		}
		return d.incomplete(md, resource, fmt.Sprintf(
			"the %s of provider %q are not visible in this module (unseen_provider_defaults = %q)", d.Name, key, d.unseen)), nil
	}
	defaults, ok := d.cache[key]
	if !ok {
		if defaults, err = d.Read(d.runner, block); err != nil {
			return md, err
		}
		d.cache[key] = defaults
	}
	if defaults.Invalid != "" || defaults.Missing {
		return md, nil // Terraform reports defaults that aren't a map itself.
	}

	out := present(md, resource)
	// Default entries are reported at the resource, which is what the issue is about.
	out.Entries = make(map[string]Value, len(defaults.Entries)+len(md.Entries))
	for k, v := range defaults.Entries {
		v.Range = out.Range
		out.Entries[k] = v
	}
	for k, v := range md.Entries {
		out.Entries[k] = v
	}
	if defaults.Incomplete {
		out = d.incomplete(out, resource, fmt.Sprintf("the %s of provider %q are not fully known without a plan", d.Name, key))
	}
	return out, nil
}

// incomplete returns md made Incomplete for reason. If md already is, the message
// gives both reasons.
func (d *providerDefaults) incomplete(md Metadata, resource *hclext.Block, reason string) Metadata {
	md = present(md, resource)
	if md.Incomplete {
		reason = md.unresolvedReason(d.kind) + "; " + reason
	}
	md.Incomplete = true
	md.UnresolvedReason = reason
	return md
}

// present returns md, or, if it is Missing, empty Metadata at the resource: once
// defaults apply, the resource no longer lacks the attribute as a whole.
func present(md Metadata, resource *hclext.Block) Metadata {
	if md.Missing {
		return Metadata{Range: resource.DefRange, Entries: map[string]Value{}}
	}
	return md
}
