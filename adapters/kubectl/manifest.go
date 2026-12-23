// Package kubectl is the adapter for kubectl_manifest resources (alekc/kubectl and
// gavinbunney/kubectl), whose Metadata is metadata.annotations / metadata.labels
// inside the YAML of `yaml_body`.
package kubectl

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
	"gopkg.in/yaml.v3"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
)

// ResourceType is the only Supported Type of the kubectl rules. Both kubectl
// providers (alekc/kubectl, gavinbunney/kubectl) name their resource this way.
const ResourceType = "kubectl_manifest"

// ManifestAdapter reads one field of metadata (annotations or labels) from the
// YAML in a kubectl_manifest's yaml_body.
type ManifestAdapter struct {
	field    string
	singular string
}

var _ core.Adapter = ManifestAdapter{}

// AnnotationsAdapter reads metadata.annotations.
func AnnotationsAdapter() ManifestAdapter {
	return ManifestAdapter{field: "annotations", singular: "annotation"}
}

// LabelsAdapter reads metadata.labels.
func LabelsAdapter() ManifestAdapter { return ManifestAdapter{field: "labels", singular: "label"} }

// NewAnnotationsRule returns the metadata_kubectl_annotations rule.
func NewAnnotationsRule() *core.Rule {
	return core.NewRule(AnnotationsAdapter())
}

// NewLabelsRule returns the metadata_kubectl_labels rule.
func NewLabelsRule() *core.Rule {
	return core.NewRule(LabelsAdapter())
}

func (a ManifestAdapter) RuleName() string { return "metadata_kubectl_" + a.field }

func (a ManifestAdapter) Kind() core.Kind {
	return core.Kind{Singular: a.singular, Container: "metadata." + a.field}
}

func (ManifestAdapter) SupportedTypes() []string { return []string{ResourceType} }

func (ManifestAdapter) Schema() *hclext.BodySchema {
	return &hclext.BodySchema{Attributes: []hclext.AttributeSchema{{Name: "yaml_body"}}}
}

func (a ManifestAdapter) Extract(runner tflint.Runner, resource *hclext.Block) (core.Metadata, error) {
	attr, ok := resource.Body.Attributes["yaml_body"]
	if !ok {
		return core.Metadata{Missing: true}, nil
	}
	// yamlencode(x): read x itself, which keeps precise ranges and gives the literal
	// fallback when parts of x are unknown.
	if call, diags := hcl.ExprCall(attr.Expr); !diags.HasErrors() && call.Name == "yamlencode" && len(call.Arguments) == 1 {
		if fc, ok := attr.Expr.(*hclsyntax.FunctionCallExpr); !ok || !fc.ExpandFinal {
			return core.ReadMapAt(runner, call.Arguments[0], "metadata", a.field)
		}
	}
	val, err := core.Evaluate(runner, attr.Expr)
	switch {
	case err != nil:
		return core.Metadata{}, err
	case !val.IsWhollyKnown():
		return core.Metadata{Incomplete: true, Range: attr.Expr.Range()}, nil
	case val.IsNull():
		return core.Metadata{Missing: true}, nil
	}
	body, err := convert.Convert(val, cty.String)
	if err != nil {
		return core.Metadata{}, fmt.Errorf("%s: yaml_body: %w", attr.Expr.Range(), err)
	}
	return a.fromYAML(body.AsString(), attr.Expr.Range())
}

// fromYAML reads the metadata from a known yaml_body. Every entry is reported at rng.
func (a ManifestAdapter) fromYAML(body string, rng hcl.Range) (core.Metadata, error) {
	md := core.Metadata{Range: rng, Entries: map[string]core.Value{}}
	docs, err := documents(body)
	if err != nil {
		md.Incomplete = true
		md.UnresolvedReason = "yaml_body is not valid YAML: " + err.Error()
		return md, nil
	}
	if len(docs) > 1 {
		md.Invalid = fmt.Sprintf("yaml_body has %d non-empty YAML documents: a %s must contain exactly one", len(docs), ResourceType)
		return md, nil
	}
	if len(docs) == 0 {
		return md, nil
	}
	fields, invalid := lookup(docs[0], "metadata", a.field)
	if invalid != "" {
		md.Invalid = invalid
		return md, nil
	}
	if fields == nil {
		return md, nil
	}
	for i := 0; i+1 < len(fields.Content); i += 2 {
		key := deref(fields.Content[i])
		if key.Kind != yaml.ScalarNode {
			md.Invalid = fmt.Sprintf("%q has a key that isn't a scalar, at YAML line %d", "metadata."+a.field, key.Line)
			return md, nil
		}
		md.Entries[key.Value] = core.Value{Value: scalar(fields.Content[i+1]), Range: rng}
	}
	return md, nil
}

// documents parses body and returns the root node of each non-empty YAML document.
// Empty documents, e.g. from a leading or trailing `---`, are left out.
func documents(body string) ([]*yaml.Node, error) {
	var docs []*yaml.Node
	dec := yaml.NewDecoder(strings.NewReader(body))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return docs, nil
		}
		if err != nil {
			return nil, err
		}
		if len(doc.Content) == 0 {
			continue
		}
		root := doc.Content[0]
		if root.Kind == yaml.ScalarNode && root.ShortTag() == "!!null" {
			continue
		}
		docs = append(docs, root)
	}
}

// lookup follows path through mappings. It returns nil when a step is absent or
// null, and the Invalid message when a step is neither null nor a mapping.
func lookup(root *yaml.Node, path ...string) (*yaml.Node, string) {
	n := root
	for depth := 0; ; depth++ {
		n = deref(n)
		switch {
		case n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null":
			return nil, ""
		case n.Kind != yaml.MappingNode:
			what := "the YAML document"
			if depth > 0 {
				what = fmt.Sprintf("%q", strings.Join(path[:depth], "."))
			}
			return nil, fmt.Sprintf("%s must be a map, got %s", what, kindName(n.Kind))
		case depth == len(path):
			return n, ""
		}
		var next *yaml.Node
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := deref(n.Content[i]); k.Kind == yaml.ScalarNode && k.Value == path[depth] {
				next = n.Content[i+1]
			}
		}
		if next == nil {
			return nil, ""
		}
		n = next
	}
}

func kindName(k yaml.Kind) string {
	switch k {
	case yaml.SequenceNode:
		return "sequence"
	case yaml.ScalarNode:
		return "scalar"
	default:
		return "other"
	}
}

// deref follows YAML aliases (`*name`) to the anchored node.
func deref(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// scalar reads n as a metadata value: a scalar's text as written (`3` is "3").
// Null, and anything that isn't a scalar, is "".
func scalar(n *yaml.Node) string {
	n = deref(n)
	if n.Kind != yaml.ScalarNode || n.ShortTag() == "!!null" {
		return ""
	}
	return n.Value
}
