// Package core holds everything the metadata rules share: rule config parsing,
// matching Required Entries against a resource's Metadata, and emitting issues.
//
// Provider specifics live in adapters (see the Adapter interface). Adding a provider
// means, outside core: adding it to the generator in schemas/gen (its lists of
// Supported Types are then embedded and read with schemas.Types or schemas.Set),
// writing an Adapter and wrapping it with NewRule, and registering the rule in
// main.go. Core changes only when the provider needs something no adapter has used
// yet. What core already offers beyond Adapter:
//
//   - DefaultsAdapter: the provider sets Provider Defaults on the provider block
//     (ADR-0005). Core finds the block a resource uses, reads the defaults with the
//     adapter's ProviderDefaults, combines them with the resource's Metadata, and
//     handles provider blocks outside the module (`unseen_provider_defaults`).
//   - ARMTypesAdapter: the resources have an ARM Type. Only such rules accept
//     `exclude_arm_types`; core rejects it for the others.
//   - Metadata.Skip: a resource of a Supported Type that can't carry the Metadata
//     Kind (e.g. an azapi_resource whose ARM Type has no tags) is not checked.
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

// ARMTypesAdapter is an Adapter whose resources have an ARM Type. Only rules with
// such an adapter accept the `exclude_arm_types` option.
type ARMTypesAdapter interface {
	Adapter
	// ExcludeARMTypes returns the adapter, but skipping resources of the given ARM
	// Types. It returns an error, for the config, if one of them isn't known.
	ExcludeARMTypes(armTypes []string) (Adapter, error)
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
	// Skip is true when this resource can't carry the Metadata Kind although its
	// resource type is Supported, e.g. an azapi_resource whose ARM Type has no tags.
	// The resource is then not checked.
	Skip bool
	// Missing is true when the resource has no metadata attribute/block at all.
	// Every Required Entry is then a Violation, reported at the resource.
	Missing bool
	// Incomplete is true when parts of the metadata that can't be determined without
	// a plan could supply keys that aren't in Entries. A Required Entry whose key is
	// absent is then Unresolved instead of a Violation (ADR-0002).
	Incomplete bool
	// UnresolvedReason, if set, replaces the generic reason in the messages of
	// Unresolved entries whose key is absent from an Incomplete Metadata, e.g.
	// "yaml_body is not valid YAML: ...".
	UnresolvedReason string
	// Invalid, if set, means the metadata itself is a Violation, e.g. a value known
	// not to be a map where one is expected (ReadMapAt), or a yaml_body
	// with several YAML documents. Match then reports this one message at Range
	// instead of judging the Required Entries.
	Invalid string
	// Range is where missing keys are reported, normally the metadata attribute.
	Range hcl.Range
	// Entries holds the metadata entries whose keys could be read, by key.
	Entries map[string]Value
}

// Value is one metadata entry.
type Value struct {
	Value string
	// Unknown is true when the key is present but its value can't be determined
	// without a plan. Value is then empty.
	Unknown bool
	// Range is where a wrong value is reported.
	Range hcl.Range
}
