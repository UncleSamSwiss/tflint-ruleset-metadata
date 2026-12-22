# tflint-ruleset-metadata

A [TFLint](https://github.com/terraform-linters/tflint) plugin that requires specific metadata keys and values on Terraform resources: Azure tags, and (planned) Kubernetes annotations and labels. Terms are defined in [GLOSSARY.md](GLOSSARY.md).

> Work in progress (v0.1). Only `metadata_azurerm_tags` exists so far, checked against a small hand-seeded list of resource types.

## Installation

```hcl
plugin "metadata" {
  enabled = true
  source  = "github.com/UncleSamSwiss/tflint-ruleset-metadata"
  version = "0.1.0"
}
```

## Rules

All rules are off by default.

### metadata_azurerm_tags

```hcl
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject", owner = "*" }
  severity = "error" # error (default) | warning | notice
}
```

One issue is reported per Required Entry that isn't satisfied: at the resource when `tags` is missing, at `tags` when a key is missing, and at the value when it differs. Keys and values are compared case-sensitively ([ADR-0003](docs/adr/0003-case-sensitive-azure-tag-keys.md)). `*` as the whole expected value accepts any value, including an empty one.

`severity` is implemented by the plugin itself, because TFLint can't change a rule's severity in config ([ADR-0001](docs/adr/0001-plugin-provided-rule-severity.md)).

## Development

Go is pinned to 1.25 (newer Go breaks the SDK's gRPC dependency).

```sh
make test     # unit tests
make install  # build and copy into ~/.tflint.d/plugins
```

`testdata/e2e/azurerm` is a fixture for running a local build with the real `tflint` binary (`TFLINT_PLUGIN_DIR=<dir with the binary> tflint --init && tflint`).
