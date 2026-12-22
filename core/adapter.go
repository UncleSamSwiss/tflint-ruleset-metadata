// Package core holds everything the metadata rules share: rule config parsing,
// matching Required Entries against a resource's Metadata, and emitting issues.
//
// Provider specifics live in adapters (see the Adapter interface). Adding a provider
// means writing a new Adapter and wrapping it with NewRule; nothing in core changes.
package core

import (
	"github.com/hashicorp/hcl/v2"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

// Adapter is the provider-specific half of a rule. It answers only two questions:
// which resource types it covers, and how to read the Metadata of one resource.
type Adapter interface {
	// RuleName is the TFLint rule name, e.g. "metadata_azurerm_tags".
	RuleName() string
	// Kind names the Metadata Kind in issue messages.
	Kind() Kind
	// SupportedTypes lists the resource types that can carry this Metadata Kind.
	SupportedTypes() []string
	// Schema is the body schema requested for each resource block. It must cover
	// everything Extract reads.
	Schema() *hclext.BodySchema
	// Extract reads the Metadata of one resource block, fetched with Schema().
	Extract(runner tflint.Runner, resource *hclext.Block) (Metadata, error)
}

// Kind describes a Metadata Kind for issue messages.
type Kind struct {
	// Singular names one entry, e.g. "tag", "annotation".
	Singular string
	// Container names where the entries live, e.g. "tags", "metadata.annotations".
	Container string
}

// Metadata is what an Adapter extracts from one resource.
type Metadata struct {
	// Missing is true when the resource has no metadata attribute/block at all.
	// Every Required Entry is then a Violation, reported at the resource.
	Missing bool
	// Known is false when the metadata could not be evaluated without a plan.
	// TODO(#5): literal fallback and Unresolved entries. Until then, unknown metadata is skipped.
	Known bool
	// Range is where missing keys are reported, normally the metadata attribute.
	Range hcl.Range
	// Entries holds the metadata entries that could be read, by key.
	Entries map[string]Value
}

// Value is one metadata entry.
type Value struct {
	Value string
	// Range is where a wrong value is reported.
	Range hcl.Range
}
