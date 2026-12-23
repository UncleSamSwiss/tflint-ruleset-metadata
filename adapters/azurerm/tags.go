// Package azurerm is the adapter for hashicorp/azurerm resources, whose Metadata is
// the top-level `tags` attribute.
package azurerm

import (
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

// TagsAdapter reads `tags` from azurerm resources.
type TagsAdapter struct{}

var _ core.Adapter = TagsAdapter{}

// NewTagsRule returns the metadata_azurerm_tags rule.
func NewTagsRule() *core.Rule { return core.NewRule(TagsAdapter{}) }

func (TagsAdapter) RuleName() string { return "metadata_azurerm_tags" }

func (TagsAdapter) Kind() core.Kind { return core.Kind{Singular: "tag", Container: "tags"} }

func (TagsAdapter) SupportedTypes() []string { return schemas.Types(schemas.AzurermTags) }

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
