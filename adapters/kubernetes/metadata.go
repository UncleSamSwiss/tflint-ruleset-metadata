// Package kubernetes is the adapter for hashicorp/kubernetes resources, whose Metadata
// is `metadata { annotations }` / `metadata { labels }`, or for kubernetes_manifest
// `manifest.metadata.annotations` / `manifest.metadata.labels`.
//
// Only top-level metadata is read; nested metadata such as pod templates is not.
package kubernetes

import (
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/internal/k8s"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

const manifestType = "kubernetes_manifest"

// MetadataAdapter reads one metadata attribute (annotations or labels).
type MetadataAdapter struct {
	field k8s.Field
	// types names the list of Supported Types in package schemas.
	types string
}

var _ core.Adapter = MetadataAdapter{}

// NewAnnotationsRule returns the metadata_kubernetes_annotations rule.
func NewAnnotationsRule() *core.Rule {
	return core.NewRule(MetadataAdapter{field: k8s.Annotations, types: schemas.KubernetesAnnotations})
}

// NewLabelsRule returns the metadata_kubernetes_labels rule.
func NewLabelsRule() *core.Rule {
	return core.NewRule(MetadataAdapter{field: k8s.Labels, types: schemas.KubernetesLabels})
}

func (a MetadataAdapter) RuleName() string { return "metadata_kubernetes_" + a.field.Name }

func (a MetadataAdapter) Kind() core.Kind { return a.field.Kind }

func (a MetadataAdapter) SupportedTypes() []string { return schemas.Types(a.types) }

// Schema covers both shapes: the `metadata` block of regular types and the
// `manifest` attribute of kubernetes_manifest.
func (a MetadataAdapter) Schema() *hclext.BodySchema {
	return &hclext.BodySchema{
		Attributes: []hclext.AttributeSchema{{Name: "manifest"}},
		Blocks: []hclext.BlockSchema{{
			Type: "metadata",
			Body: &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: a.field.Name}}},
		}},
	}
}

func (a MetadataAdapter) Extract(runner tflint.Runner, resource *hclext.Block) (core.Metadata, error) {
	if resource.Labels[0] == manifestType {
		attr, ok := resource.Body.Attributes["manifest"]
		if !ok {
			return core.Metadata{Missing: true}, nil
		}
		return core.ReadMapAt(runner, attr.Expr, "metadata", a.field.Name)
	}

	// The provider allows exactly one metadata block.
	for _, b := range resource.Body.Blocks {
		if b.Type != "metadata" {
			continue
		}
		if attr, ok := b.Body.Attributes[a.field.Name]; ok {
			return core.ReadMapAt(runner, attr.Expr)
		}
	}
	return core.Metadata{Missing: true}, nil
}
