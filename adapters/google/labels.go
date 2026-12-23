// Package google is the adapter for hashicorp/google and hashicorp/google-beta
// resources, whose Metadata is the top-level `labels` map attribute. The computed
// `effective_labels` and `terraform_labels` are never read.
package google

import (
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

// LabelsAdapter reads `labels` from google and google-beta resources.
type LabelsAdapter struct{}

var _ core.Adapter = LabelsAdapter{}

// NewLabelsRule returns the metadata_google_labels rule.
func NewLabelsRule() *core.Rule { return core.NewRule(LabelsAdapter{}) }

func (LabelsAdapter) RuleName() string { return "metadata_google_labels" }

func (LabelsAdapter) Kind() core.Kind { return core.Kind{Singular: "label", Container: "labels"} }

func (LabelsAdapter) SupportedTypes() []string { return schemas.Types(schemas.GoogleLabels) }

func (LabelsAdapter) Schema() *hclext.BodySchema {
	return &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: "labels"}}}
}

func (LabelsAdapter) Extract(runner tflint.Runner, resource *hclext.Block) (core.Metadata, error) {
	attr, ok := resource.Body.Attributes["labels"]
	if !ok {
		return core.Metadata{Missing: true}, nil
	}
	return core.ReadMapAt(runner, attr.Expr)
}

var _ core.DefaultsAdapter = LabelsAdapter{}

// receivesDefaults are the Supported Types the provider merges default_labels into:
// those that also have `effective_labels`.
var receivesDefaults = func() map[string]bool {
	m := map[string]bool{}
	for _, t := range schemas.Types(schemas.GoogleLabelsDefaults) {
		m[t] = true
	}
	return m
}()

// ProviderDefaults reads `default_labels` from `provider "google"` and
// `provider "google-beta"` blocks, merged per key. A resource without a `provider`
// argument uses the unaliased google block (its type prefix), so google-beta is only
// used through an explicit `provider = google-beta[.alias]`.
func (LabelsAdapter) ProviderDefaults() core.ProviderDefaults {
	return core.ProviderDefaults{
		Name:      "default_labels",
		Providers: []string{"google", "google-beta"},
		Schema:    &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: "default_labels"}}},
		Read: func(runner tflint.Runner, provider *hclext.Block) (core.Metadata, error) {
			attr, ok := provider.Body.Attributes["default_labels"]
			if !ok {
				return core.Metadata{Missing: true}, nil
			}
			return core.ReadMapAt(runner, attr.Expr)
		},
		Receives: func(_ tflint.Runner, resource *hclext.Block) (bool, error) {
			return receivesDefaults[resource.Labels[0]], nil
		},
		Precedence: core.PerKey,
	}
}
