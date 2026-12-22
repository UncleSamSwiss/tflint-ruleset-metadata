# tflint-ruleset-metadata

A [TFLint](https://github.com/terraform-linters/tflint) plugin that requires specific metadata keys and values on Terraform resources: Azure tags, and (planned) Kubernetes annotations and labels. Terms are defined in [GLOSSARY.md](GLOSSARY.md).

> Work in progress (v0.1). Only `metadata_azurerm_tags` exists so far, checked against a small hand-seeded list of resource types.

## Installation

```hcl
plugin "metadata" {
  enabled = true
  source  = "github.com/UncleSamSwiss/tflint-ruleset-metadata"
  version = "0.1.0"

  # Recommended: fail `tflint --init` unless the release's GitHub artifact attestation verifies.
  signature = "attestation"
}
```

Then run `tflint --init`. Releases are signed with [GitHub artifact attestations](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds), so no `signing_key` is needed ([ADR-0004](docs/adr/0004-release-signing-with-artifact-attestations.md)). You can also check a download yourself with `gh attestation verify <file> --repo UncleSamSwiss/tflint-ruleset-metadata`.

## Rules

All rules are off by default.

### metadata_azurerm_tags

```hcl
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject", owner = "*" }
  severity   = "error"   # error (default) | warning | notice, for Violations
  unresolved = "warning" # warning (default) | ignore | error, for Unresolved entries
}
```

One issue is reported per Required Entry that isn't satisfied: at the resource when `tags` is missing, at `tags` when a key is missing, and at the value when it differs. Keys and values are compared case-sensitively ([ADR-0003](docs/adr/0003-case-sensitive-azure-tag-keys.md)). `*` as the whole expected value accepts any value, including an empty one.

`severity` and `unresolved` are implemented by the plugin itself, because TFLint can't change a rule's severity in config ([ADR-0001](docs/adr/0001-plugin-provided-rule-severity.md)).

## Unknown values

TFLint can't know every value without a plan: a variable without a default, a resource attribute, and so on. One unknown element makes TFLint treat the whole map as unknown, so the plugin falls back to reading the expression itself: a literal `{ ... }` map has each value evaluated on its own, `local.NAME` is followed to the local's expression, and `merge(a, b, ...)` combines its arguments in order (later ones win).

Each Required Entry is then judged on its own ([ADR-0002](docs/adr/0002-per-entry-unresolved-semantics.md)):

| Situation | Result |
|---|---|
| key present with the expected value | pass |
| key present, value unknown | Unresolved |
| key absent, but an unknown part (e.g. `var.extra` in `merge(local.common, var.extra)`) could supply it | Unresolved |
| key absent, metadata fully known | Violation |
| known correct value, followed by an unknown `merge` argument | pass |

Unresolved entries are reported as separate issues at the `unresolved` severity, never as Violations.

## Development

Go is pinned to 1.25 (newer Go breaks the SDK's gRPC dependency).

```sh
make test     # unit tests
make install  # build and copy into ~/.tflint.d/plugins
```

### Releasing

Push a tag `vX.Y.Z` (or `vX.Y.Z-rc.N` for a pre-release). The `release` workflow builds static binaries with GoReleaser, using the Go version from `go.mod` like CI, attests `checksums.txt` and the zips, and then publishes the release. To check the release layout locally:

```sh
goreleaser release --snapshot --clean && scripts/check-dist.sh
```

`testdata/e2e/azurerm` is a fixture for running a local build with the real `tflint` binary (`TFLINT_PLUGIN_DIR=<dir with the binary> tflint --init && tflint`).
