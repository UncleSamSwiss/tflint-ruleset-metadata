// Package k8s holds what the kubernetes and kubectl adapters share: the Kubernetes
// object metadata fields that carry a Metadata Kind.
package k8s

import "github.com/UncleSamSwiss/tflint-ruleset-metadata/core"

// Field is a map field of a Kubernetes object's metadata.
type Field struct {
	// Name is the field inside metadata: "annotations" or "labels".
	Name string
	Kind core.Kind
}

// Annotations is metadata.annotations.
var Annotations = Field{Name: "annotations", Kind: core.Kind{Singular: "annotation", Container: "metadata.annotations"}}

// Labels is metadata.labels.
var Labels = Field{Name: "labels", Kind: core.Kind{Singular: "label", Container: "metadata.labels"}}
