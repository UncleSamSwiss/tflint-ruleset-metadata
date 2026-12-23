// Package aws is the adapter for hashicorp/aws resources, whose Metadata is the
// top-level `tags` map attribute. The computed `tags_all` is never read.
package aws

import (
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

// TagsAdapter reads `tags` from aws resources.
type TagsAdapter struct{}

var _ core.Adapter = TagsAdapter{}

// NewTagsRule returns the metadata_aws_tags rule.
func NewTagsRule() *core.Rule { return core.NewRule(TagsAdapter{}) }

func (TagsAdapter) RuleName() string { return "metadata_aws_tags" }

func (TagsAdapter) Kind() core.Kind { return core.Kind{Singular: "tag", Container: "tags"} }

func (TagsAdapter) SupportedTypes() []string { return schemas.Types(schemas.AwsTags) }

func (TagsAdapter) Schema() *hclext.BodySchema {
	return &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: "tags"}}}
}

func (TagsAdapter) Extract(runner tflint.Runner, resource *hclext.Block) (core.Metadata, error) {
	attr, ok := resource.Body.Attributes["tags"]
	if !ok {
		return core.Metadata{Missing: true}, nil
	}
	return core.ReadMapAt(runner, attr.Expr)
}

var _ core.DefaultsAdapter = TagsAdapter{}

// receivesDefaults are the Supported Types the provider merges default_tags into:
// those that also have `tags_all`.
var receivesDefaults = func() map[string]bool {
	m := map[string]bool{}
	for _, t := range schemas.Types(schemas.AwsTagsDefaults) {
		m[t] = true
	}
	return m
}()

// ProviderDefaults reads `default_tags { tags = ... }` from the provider block, merged
// per key. `ignore_tags` is not read.
func (TagsAdapter) ProviderDefaults() core.ProviderDefaults {
	return core.ProviderDefaults{
		Name:      "default_tags",
		Providers: []string{"aws"},
		Schema: &hclext.BodySchema{Blocks: []hclext.BlockSchema{{
			Type: "default_tags",
			Body: &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: "tags"}}},
		}}},
		Read: func(runner tflint.Runner, provider *hclext.Block) (core.Metadata, error) {
			// The provider allows one default_tags block.
			for _, b := range provider.Body.Blocks {
				if attr, ok := b.Body.Attributes["tags"]; ok {
					return core.ReadMapAt(runner, attr.Expr)
				}
			}
			return core.Metadata{Missing: true}, nil
		},
		Receives: func(_ tflint.Runner, resource *hclext.Block) (bool, error) {
			return receivesDefaults[resource.Labels[0]], nil
		},
		Precedence: core.PerKey,
	}
}
