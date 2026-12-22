# tflint-ruleset-metadata

A [TFLint](https://github.com/terraform-linters/tflint) plugin that requires specific metadata keys and values on Terraform resources: Azure tags, and Kubernetes annotations and labels. Terms are defined in [GLOSSARY.md](GLOSSARY.md).

> Work in progress (v0.1). The kubectl rules don't exist yet.

## Installation

```hcl
plugin "metadata" {
  enabled = true
  source  = "github.com/UncleSamSwiss/tflint-ruleset-metadata"
  version = "0.1.0"

  # Recommended: fail `tflint --init` unless the release's GitHub artifact attestation verifies.
  signature = "attestation"

  # Optional. {{ module_dir }} is measured from <Repo Root>/<base_dir>, or from
  # base_dir itself if it is absolute. Default: the Repo Root (nearest .git).
  base_dir = "terraform"

  # Optional. Modules outside base_dir: "skip" (default) checks everything but the
  # values that use {{ module_dir }} (their keys must still be present); "error"
  # reports one issue per resource with such an entry.
  outside_base_dir = "skip"
}
```

`base_dir` and `outside_base_dir` can be overridden per rule. tflint looks for `.tflint.hcl` in each module directory, so with `--recursive` pass the shared config explicitly: `tflint --recursive --config="$PWD/.tflint.hcl"`.

Then run `tflint --init`. Releases are signed with [GitHub artifact attestations](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds), so no `signing_key` is needed ([ADR-0004](docs/adr/0004-release-signing-with-artifact-attestations.md)). You can also check a download yourself with `gh attestation verify <file> --repo UncleSamSwiss/tflint-ruleset-metadata`.

## Rules

All rules are off by default.

### metadata_azurerm_tags

```hcl
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject", owner = "*", "terraform-dir" = "{{ module_dir }}" }
  severity   = "error"   # error (default) | warning | notice, for Violations
  unresolved = "warning" # warning (default) | ignore | error, for Unresolved entries
}
```

`{{ module_dir }}` is replaced with the Module Directory: the linted module's path relative to the Base Directory, with forward slashes, and `.` for the Base Directory itself. It is the same for a plain run, `--chdir`, `--recursive` and `--chdir --recursive`.

One issue is reported per Required Entry that isn't satisfied: at the resource when `tags` is missing, at `tags` when a key is missing, and at the value when it differs. Keys and values are compared case-sensitively ([ADR-0003](docs/adr/0003-case-sensitive-azure-tag-keys.md)). `*` as the whole expected value accepts any value, including an empty one.

`severity` and `unresolved` are implemented by the plugin itself, because TFLint can't change a rule's severity in config ([ADR-0001](docs/adr/0001-plugin-provided-rule-severity.md)).

### metadata_kubernetes_annotations and metadata_kubernetes_labels

```hcl
rule "metadata_kubernetes_annotations" {
  enabled  = true
  required = { "example.com/project" = "MyProject", "example.com/dir" = "{{ module_dir }}" }
}

rule "metadata_kubernetes_labels" {
  enabled  = true
  required = { "app.kubernetes.io/part-of" = "MyProject" }
}
```

Same options and behaviour as `metadata_azurerm_tags` (`required`, `severity`, `unresolved`, `exclude`, `base_dir`, `outside_base_dir`). They check `hashicorp/kubernetes` resources whose top-level `metadata` block has `annotations` (or `labels`), read from `metadata { annotations = {...} }`, and `kubernetes_manifest`, read from `manifest.metadata.annotations` (or `labels`). Only top-level metadata is checked, not pod templates. `kubernetes_annotations`, `kubernetes_labels` and the `*_data` types manage other objects and aren't checked.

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
make test     # unit tests, plus end-to-end tests if tflint is on PATH
make e2e      # end-to-end tests only (e2e/, harness in internal/e2etest); requires tflint
make install  # build and copy into ~/.tflint.d/plugins
```

### Supported Type lists

The lists in `schemas/` are generated from the provider versions pinned in `schemas/gen/versions.txt` (needs `terraform` on PATH):

```sh
go generate ./schemas                                  # regenerate for the pinned versions
(cd schemas && go run ./gen -bump -report /tmp/r.md)   # raise the pins to the latest registry versions, regenerate, summarize
scripts/open-bump-pr_test.sh                           # tests for the PR step of the scheduled bump
```

The `bump providers` workflow does the bump every Monday (or on demand via *Run workflow*) and opens or updates a PR on `bot/bump-providers` that lists the added and removed types. Nothing happens when every pin is already the latest version. PRs opened by a workflow don't trigger other workflows, so it dispatches the `build` workflow on the PR branch itself; its checks show on the PR.

One-time setup: enable *Settings > Actions > General > Workflow permissions > Allow GitHub Actions to create and approve pull requests*, otherwise the workflow can't open the PR.

### Releasing

Push a tag `vX.Y.Z` (or `vX.Y.Z-rc.N` for a pre-release). The `release` workflow builds static binaries with GoReleaser, using the Go version from `go.mod` like CI, attests `checksums.txt` and the zips, and then publishes the release. To check the release layout locally:

```sh
goreleaser release --snapshot --clean && scripts/check-dist.sh
```

`testdata/e2e/azurerm` is a fixture for running a local build with the real `tflint` binary (`TFLINT_PLUGIN_DIR=<dir with the binary> tflint --init && tflint`).
