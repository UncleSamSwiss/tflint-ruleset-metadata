// Package azapi is the adapter for Azure/azapi resources, whose Metadata is the
// `tags` of azapi_resource: the top-level `tags` attribute or `body.tags`, checked only
// when the resource's ARM Type can carry tags. The provider's `default_tags` are used
// for a resource that sets neither.
package azapi

import (
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

// TagsAdapter reads the tags of azapi_resource resources.
type TagsAdapter struct {
	// excluded holds the excluded ARM Types (exclude_arm_types).
	excluded armTypeSet
}

var _ core.ARMTypesAdapter = TagsAdapter{}

// NewTagsRule returns the metadata_azapi_tags rule.
func NewTagsRule() *core.Rule { return core.NewRule(TagsAdapter{}) }

func (TagsAdapter) RuleName() string { return "metadata_azapi_tags" }

func (TagsAdapter) Kind() core.Kind { return core.Kind{Singular: "tag", Container: "tags"} }

func (TagsAdapter) SupportedTypes() []string { return schemas.Types(schemas.AzapiTags) }

func (TagsAdapter) Schema() *hclext.BodySchema {
	return &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: "type"}, {Name: "tags"}, {Name: "body"}}}
}

// unknownTypeReason explains the Unresolved entries of a resource that sets no tags
// and whose ARM Type isn't known.
const unknownTypeReason = `"type" is not known without a plan, so whether its ARM Type can carry tags is unknown`

// ExcludeARMTypes returns the adapter, but skipping resources of the given ARM Types.
func (a TagsAdapter) ExcludeARMTypes(armTypes []string) (core.Adapter, error) {
	excluded, err := newARMTypeSet(armTypes)
	if err != nil {
		return nil, err
	}
	a.excluded = excluded
	return a, nil
}

func (a TagsAdapter) Extract(runner tflint.Runner, resource *hclext.Block) (core.Metadata, error) {
	// azapi requires `type`; without one (or with a known non-string) there is
	// nothing to check.
	typ, ok := resource.Body.Attributes["type"]
	if !ok {
		return core.Metadata{Skip: true}, nil
	}
	val, err := core.Evaluate(runner, typ.Expr)
	if err != nil {
		return core.Metadata{}, err
	}
	typeKnown := val.IsWhollyKnown()
	if typeKnown && (val.IsNull() || val.Type() != cty.String || !canCarryTags(val.AsString()) || a.excluded.has(val.AsString())) {
		return core.Metadata{Skip: true}, nil
	}

	md, err := readTags(runner, resource)
	if err != nil || typeKnown {
		return md, err
	}
	// The resource sets no tags: if its ARM Type can't carry any, that's right.
	if md.Missing {
		return core.Metadata{Incomplete: true, UnresolvedReason: unknownTypeReason, Range: resource.DefRange}, nil
	}
	return md, nil
}

// readTags reads the tags of an azapi_resource: the top-level `tags` attribute, or
// else `body.tags` (azapi rejects setting both). Missing means neither is set.
func readTags(runner tflint.Runner, resource *hclext.Block) (core.Metadata, error) {
	if attr, ok := resource.Body.Attributes["tags"]; ok {
		return core.ReadMapAt(runner, attr.Expr)
	}
	body, ok := resource.Body.Attributes["body"]
	if !ok {
		return core.Metadata{Missing: true}, nil
	}
	// A body known to have no `tags` key sets no tags.
	top, err := core.ReadMapAt(runner, body.Expr)
	if err != nil {
		return core.Metadata{}, err
	}
	if _, has := top.Entries["tags"]; !has && !top.Incomplete && top.Invalid == "" {
		return core.Metadata{Missing: true}, nil
	}
	return core.ReadMapAt(runner, body.Expr, "tags")
}

var _ core.DefaultsAdapter = TagsAdapter{}

// ProviderDefaults reads `default_tags` from the provider block. azapi uses them only
// for a resource that sets no tags, top-level or in `body` (whole-map precedence).
func (TagsAdapter) ProviderDefaults() core.ProviderDefaults {
	return core.ProviderDefaults{
		Name:      "default_tags",
		Providers: []string{"azapi"},
		Schema:    &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: "default_tags"}}},
		Read: func(runner tflint.Runner, provider *hclext.Block) (core.Metadata, error) {
			attr, ok := provider.Body.Attributes["default_tags"]
			if !ok {
				return core.Metadata{Missing: true}, nil
			}
			md, err := core.ReadMapAt(runner, attr.Expr)
			// azapi ignores empty default_tags.
			if err == nil && !md.Incomplete && md.Invalid == "" && len(md.Entries) == 0 {
				return core.Metadata{Missing: true}, nil
			}
			return md, err
		},
		// Extract skips the resources whose ARM Type can't carry tags.
		Receives:   func(tflint.Runner, *hclext.Block) (bool, error) { return true, nil },
		Precedence: core.WholeMap,
	}
}
