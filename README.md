# tflint-ruleset-metadata

A [TFLint](https://github.com/terraform-linters/tflint) plugin that requires specific metadata keys **and values** on Terraform resources: AWS tags, Azure tags (azurerm and azapi), Google Cloud labels, and Kubernetes annotations and labels. An expected value can be a fixed string, `*` (any value), or `{{ module_dir }}`, the directory of the module being linted.

Supported providers: `hashicorp/aws`, `hashicorp/azurerm`, `Azure/azapi`, `hashicorp/google`, `hashicorp/google-beta`, `hashicorp/kubernetes`, and kubectl (`alekc/kubectl` and `gavinbunney/kubectl`). Terms such as Required Entry, Violation and Unresolved are defined in [GLOSSARY.md](GLOSSARY.md); design decisions are recorded in [docs/adr/](docs/adr).

## Installation

Add the plugin to `.tflint.hcl` and run `tflint --init`:

```hcl
plugin "metadata" {
  enabled = true
  source  = "github.com/UncleSamSwiss/tflint-ruleset-metadata"
  version = "0.1.0"

  # Recommended: fail `tflint --init` unless the release's GitHub artifact attestation verifies.
  signature = "attestation"
}
```

Releases are signed with [GitHub artifact attestations](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds), so no `signing_key` is needed ([ADR-0004](docs/adr/0004-release-signing-with-artifact-attestations.md)). Without `signature = "attestation"`, TFLint's default (`auto`) also verifies the attestation, but would silently install an unsigned file if no attestation were found. You can check a download yourself with `gh attestation verify <file> --repo UncleSamSwiss/tflint-ruleset-metadata`.

**Use `--config` with `--recursive` and `--chdir`.** TFLint looks for `.tflint.hcl` in each module directory, not in the directory it was started from, and silently falls back to its default configuration (which doesn't load this plugin) when it finds none. Pass the shared file explicitly:

```sh
tflint --recursive --config="$PWD/.tflint.hcl"
```

## Example configuration

A complete `.tflint.hcl` that enables all seven rules. Copy it, then change the Required Entries to your own:

```hcl
plugin "metadata" {
  enabled   = true
  source    = "github.com/UncleSamSwiss/tflint-ruleset-metadata"
  version   = "0.1.0"
  signature = "attestation"

  # Optional: {{ module_dir }} is measured from <Repo Root>/terraform.
  base_dir = "terraform"
  # Optional: "skip" (default) or "error" for modules outside base_dir.
  outside_base_dir = "skip"
  # Optional: "unresolved" (default) or "none" when the provider block isn't in the module.
  unseen_provider_defaults = "unresolved"
}

rule "metadata_aws_tags" {
  enabled = true
  required = {
    project         = "MyProject"
    owner           = "*"
    "terraform-dir" = "{{ module_dir }}"
  }
  exclude = ["aws_s3_bucket"]
}

rule "metadata_google_labels" {
  enabled = true
  # GCP label keys and values are lowercase.
  required = {
    project = "myproject"
    owner   = "*"
  }
}

rule "metadata_azurerm_tags" {
  enabled = true
  required = {
    project         = "MyProject"
    owner           = "*"                  # must be present, any value
    "terraform-dir" = "{{ module_dir }}"   # e.g. "networking/hub"
  }
  exclude    = ["azurerm_resource_group"] # Supported Types to skip
  severity   = "error"                    # for Violations: error (default) | warning | notice
  unresolved = "warning"                  # for Unresolved entries: warning (default) | ignore | error
}

rule "metadata_azapi_tags" {
  enabled           = true
  required          = { project = "MyProject" }
  exclude_arm_types = ["Microsoft.Network/networkSecurityGroups"] # ARM Types to skip
}

rule "metadata_kubernetes_annotations" {
  enabled = true
  required = {
    "example.com/project" = "MyProject"
    "example.com/dir"     = "{{ module_dir }}"
  }
}

rule "metadata_kubernetes_labels" {
  enabled  = true
  required = { "app.kubernetes.io/part-of" = "MyProject" }
  severity = "warning"
}

rule "metadata_kubectl_annotations" {
  enabled = true
  required = {
    "example.com/project" = "MyProject"
    "example.com/dir"     = "{{ module_dir }}"
  }
}

rule "metadata_kubectl_labels" {
  enabled    = true
  required   = { "app.kubernetes.io/part-of" = "MyProject" }
  unresolved = "ignore"
}
```

## Plugin options

Set in the `plugin "metadata"` block. Each one can be overridden in any rule block.

| Option | Default | Meaning |
|---|---|---|
| `base_dir` | the Repo Root | The Base Directory that `{{ module_dir }}` is measured from. A relative path is relative to the Repo Root, the nearest directory upwards from the module that contains `.git` (a directory, or a file for worktrees and submodules). An absolute path is used as is. |
| `outside_base_dir` | `"skip"` | What to do with a module outside the Base Directory (for example `../dev/foo`), which has no Module Directory. `"skip"`: check everything except the values that use `{{ module_dir }}`; those keys must still be present, as if their expected value were `*`. `"error"`: report one issue per resource that has a Required Entry using `{{ module_dir }}`, at the resource and at the rule's `severity`. |
| `unseen_provider_defaults` | `"unresolved"` | For rules with [Provider Defaults](#provider-defaults): what to assume when the provider block a resource uses isn't in the linted module, so its defaults can't be seen. `"unresolved"`: they could supply any key, so absent Required Entries are Unresolved. `"none"`: there are none, so absent Required Entries are Violations. Other rules ignore it. |

If `{{ module_dir }}` is used, `base_dir` is relative (or unset) and no `.git` is found, for example in a source tarball, the rule fails with `no .git found in <dir> or any parent directory; set an absolute base_dir`. Without `{{ module_dir }}`, no `.git` is needed.

## Rules

| Rule | Checks | Where the metadata is read |
|---|---|---|
| `metadata_aws_tags` | `aws_*` resource types with a top-level `tags` map attribute | `tags = { ... }` |
| `metadata_azurerm_tags` | `azurerm_*` resource types with a top-level `tags` attribute | `tags = { ... }` |
| `metadata_azapi_tags` | `azapi_resource`, when its ARM Type can carry tags | `tags = { ... }`; `body = { tags = { ... } }` |
| `metadata_google_labels` | `google_*` resource types of `hashicorp/google` or `hashicorp/google-beta` with a top-level `labels` map attribute | `labels = { ... }` |
| `metadata_kubernetes_annotations` | `kubernetes_*` resource types whose top-level `metadata` block has `annotations`, and `kubernetes_manifest` | `metadata { annotations = { ... } }`; `manifest.metadata.annotations` |
| `metadata_kubernetes_labels` | `kubernetes_*` resource types whose top-level `metadata` block has `labels`, and `kubernetes_manifest` | `metadata { labels = { ... } }`; `manifest.metadata.labels` |
| `metadata_kubectl_annotations` | `kubectl_manifest` (`alekc/kubectl` and `gavinbunney/kubectl`) | `metadata.annotations` in `yaml_body` |
| `metadata_kubectl_labels` | `kubectl_manifest` (`alekc/kubectl` and `gavinbunney/kubectl`) | `metadata.labels` in `yaml_body` |

All rules are **off by default**. There is one rule per provider and Metadata Kind, so each can be enabled, given a severity and silenced with `# tflint-ignore: <rule>` on its own.

Only `resource` blocks of the linted module are checked, not data sources or module calls; child modules are checked when TFLint lints their own directory (for example with `--recursive`). A resource with `count` or `for_each` is reported once per block, not once per instance. Only top-level metadata is checked: nested metadata, such as pod templates or `default_node_pool.tags`, is not.

### Rule options

Every rule takes the same options, except `exclude_arm_types`:

| Option | Default | Meaning |
|---|---|---|
| `enabled` | `false` | Turns the rule on. |
| `required` | (required) | The Required Entries: a map of key to expected value. An enabled rule with an empty or missing `required` is a config error. Quote keys that aren't plain identifiers, such as `"example.com/dir"`. |
| `exclude` | `[]` | Supported Types this rule should skip. Naming a type the rule doesn't check is a config error (`"exclude": "<type>" is not a Supported Type of this rule`), which catches typos. |
| `exclude_arm_types` | `[]` | `metadata_azapi_tags` only: [ARM Types](#metadata_azapi_tags) this rule should skip, such as `["Microsoft.Network/networkSecurityGroups"]`. An entry without `@<api-version>` matches every api-version of the type; one with it matches only that api-version. Case is ignored. Naming an ARM Type that isn't in the embedded list is a config error (`"exclude_arm_types": "<type>" is not a known ARM Type of this rule`); other rules reject the option, even when it is `[]`. |
| `severity` | `"error"` | Severity of Violations: `"error"`, `"warning"` or `"notice"`. |
| `unresolved` | `"warning"` | Severity of Unresolved entries (see [Unknown values](#unknown-values)): `"warning"`, `"error"`, or `"ignore"` to not report them. |
| `base_dir` | from the plugin block | Overrides the plugin's `base_dir` for this rule. |
| `outside_base_dir` | from the plugin block | Overrides the plugin's `outside_base_dir` for this rule. |
| `unseen_provider_defaults` | from the plugin block | Overrides the plugin's `unseen_provider_defaults` for this rule. |

**`severity` is provided by this plugin.** TFLint core can't change a rule's severity in config, and other rulesets hard-code it. This plugin sets the severity of each issue itself, so that Violations and Unresolved entries can be told apart ([ADR-0001](docs/adr/0001-plugin-provided-rule-severity.md)). TFLint's JSON output shows `notice` as `info`.

### Expected values

- **A fixed string** must match exactly. Keys and values are compared case-sensitively, Azure tag names included, even though Azure itself ignores their case ([ADR-0003](docs/adr/0003-case-sensitive-azure-tag-keys.md)).
- **`*`**, as the whole value, is the Wildcard Value: the key must be present, and any value is accepted, including `""`. It is not a glob (`"web-*"` means the literal string), and a literal `*` can't be required.
- **`{{ module_dir }}`** is replaced with the Module Directory: the linted module's directory relative to the Base Directory, with forward slashes (also on Windows), and `.` for the Base Directory itself. It is a plain token swap, so it can be part of a longer value (`"repo/{{ module_dir }}"`). It is the same whether TFLint runs from the module itself, from a parent with `--chdir`, or with `--recursive`. Any other `{{ name }}` is a config error.

Extra keys on a resource are always allowed.

### What is reported

Each unsatisfied Required Entry is its own issue:

| Situation | Reported at | Message |
|---|---|---|
| The metadata attribute or block is missing | the resource | `missing tags: required tag "project" = "MyProject"` |
| A required key is missing from fully known metadata | the metadata map | `missing required tag "project" = "MyProject"` |
| A key has a different value | the value | `tag "project" is "Other", expected "MyProject"` |
| Outside Module with `outside_base_dir = "error"` | the resource | `module is outside base_dir "/repo/terraform": cannot resolve {{ module_dir }} for tag "terraform-dir"` |
| An entry is Unresolved | the value or map | `unresolved required tag "project" = "MyProject": its value is not known without a plan` |
| A required key is absent and the Provider Defaults aren't visible | the metadata map, or the resource | `unresolved required tag "project" = "MyProject": the default_tags of provider "aws" are not visible in this module (unseen_provider_defaults = "unresolved")` |
| Both the resource's own metadata and the Provider Defaults leave a required key open | the metadata map | both reasons, joined with `; `: `unresolved required tag "project" = "MyProject": tags are not fully known without a plan; the default_tags of provider "aws" are not visible in this module (unseen_provider_defaults = "unresolved")` |

For Google Cloud the messages say `label` and `labels` instead; for Kubernetes and kubectl they say `annotation` / `label` and `metadata.annotations` / `metadata.labels`. A Wildcard Value shows as `tag "owner" (any value)`.

### metadata_aws_tags

Checks `tags` on `hashicorp/aws` resources. Only types whose top-level `tags` is a map attribute are Supported Types: types with list-shaped tags, such as the `tag {}` blocks of `aws_autoscaling_group`, are not checked. The computed `tags_all` is never read, and neither is the provider's `ignore_tags`. The provider's `default_tags` count for the types that receive them: see [Provider Defaults](#provider-defaults).

### metadata_azurerm_tags

Checks `tags` on `hashicorp/azurerm` resources. Types without a `tags` attribute in the provider schema, such as `azurerm_role_assignment` or `azurerm_storage_container`, are not checked.

### metadata_azapi_tags

Checks the tags of `Azure/azapi`'s `azapi_resource`, the only azapi resource with `tags`. They are read from the top-level `tags` argument or, if that isn't set, from `body.tags` (azapi rejects setting both). The provider's `default_tags` count as [Provider Defaults](#provider-defaults), with azapi's whole-map precedence: the top-level `tags` win, then `body.tags`, then `default_tags`, and only the first one present is used. So a resource that sets any tags, even `tags = {}`, gets no defaults and is judged on its own tags alone, and a resource that sets none is judged on `default_tags` (empty `default_tags` count as none, as in azapi). A resource that sets no tags and gets no defaults is reported at the resource, as `missing tags`.

Whether a resource is checked depends on its ARM Type, the `type` argument (`<namespace>/<type>@<api-version>`, such as `Microsoft.Resources/resourceGroups@2024-03-01`):

- An ARM Type that can carry tags is checked. The plugin embeds the list of these, generated from azapi's own schema (its bicep-types data) at the pinned azapi version: a type@api-version is in it when its resource body has a writable top-level `tags` property, or a discriminated body has one in its base properties, and it has writable scopes.
- An ARM Type that can't carry tags, such as `Microsoft.Network/virtualNetworks/subnets`, is skipped. Tag support is decided per api-version: `Microsoft.Insights/diagnosticSettings@2016-09-01` can carry tags, `@2021-05-01-preview` can't.
- ARM Types are compared ignoring case, as azapi does.
- An api-version newer than every api-version azapi knows of the type (newer than the plugin's data) is judged by the newest known api-version of that type. An unknown type, or an older api-version that isn't known, is skipped. api-versions are ordered by date, and on the same date a stable api-version is newer than a preview (or other suffix): `2024-10-01` is newer than `2024-10-01-preview`.
- A `type` that isn't known without a plan (for example `type = var.type` in a wrapper module): tags the resource sets are checked as usual; if it sets none, every Required Entry is Unresolved, as the ARM Type may not carry tags at all.
- An ARM Type listed in [`exclude_arm_types`](#rule-options) is skipped, `default_tags` included. `exclude` still takes only Terraform resource types.

### metadata_google_labels

Checks `labels` on `hashicorp/google` and `hashicorp/google-beta` resources with one rule: the Supported Types are the types of either provider whose top-level `labels` is a map attribute. Types with a `labels` block, such as `google_deployment_manager_deployment`, are not checked. The computed `effective_labels` and `terraform_labels` are never read. The `default_labels` of `provider "google"` and `provider "google-beta"` blocks count for the types that receive them: see [Provider Defaults](#provider-defaults). A resource uses a `google-beta` block only with an explicit `provider = google-beta` (or `google-beta.<alias>`); without a `provider` argument it uses the unaliased `provider "google"` block.

### metadata_kubernetes_annotations, metadata_kubernetes_labels

Check `hashicorp/kubernetes` resources. For regular resources the metadata is read from the top-level `metadata { annotations = ... }` (or `labels`) block; a missing `metadata` block or a block without the attribute is reported at the resource. For `kubernetes_manifest` it is read from `manifest.metadata.annotations` (or `labels`), including through `merge()` or locals at each level. A level that is known not to be a map, such as `metadata = "x"`, is one Violation at that value.

`kubernetes_annotations` and `kubernetes_labels` manage metadata on other objects, and the `*_data` types (such as `kubernetes_config_map_v1_data`) have no annotations or labels in their schema, so none of them are checked.

### metadata_kubectl_annotations, metadata_kubectl_labels

Check `metadata.annotations` / `metadata.labels` in the `yaml_body` of `kubectl_manifest`, which both `alekc/kubectl` and `gavinbunney/kubectl` provide. `yaml_body` can be a YAML string or heredoc, or `yamlencode({ ... })`. With `yamlencode`, the argument is read like any other metadata map (see below), so issues point at the value; with a YAML string they point at `yaml_body`.

- Two or more non-empty YAML documents in one `yaml_body` are a Violation, reported once by each enabled kubectl rule. Empty documents, such as from a leading or trailing `---`, are ignored.
- A known `yaml_body` that isn't valid YAML makes every Required Entry Unresolved, with the parse error in the message.
- `metadata` or `metadata.annotations` / `metadata.labels` that is known not to be a map is one Violation, as is a key in them that isn't a scalar.

## Supported Types

The plugin only checks resource types that can carry the Metadata Kind: a missing `tags` attribute could mean "forgotten" or "this type has no tags", and a linter can't tell which from the code. Instead of hand-written exempt lists, the lists are generated from the provider schemas (`terraform providers schema -json`) by [`schemas/gen`](schemas/gen) and embedded in the binary:

- [`schemas/aws_tags.txt`](schemas/aws_tags.txt) and [`schemas/aws_tags_defaults.txt`](schemas/aws_tags_defaults.txt) (those that receive Provider Defaults), from `hashicorp/aws`
- [`schemas/azurerm_tags.txt`](schemas/azurerm_tags.txt), from `hashicorp/azurerm`
- [`schemas/azapi_tags.txt`](schemas/azapi_tags.txt), from `Azure/azapi`; and the ARM Types that can carry tags, [`schemas/azapi_arm_types.txt`](schemas/azapi_arm_types.txt), with the newest api-version of each type in [`schemas/azapi_arm_newest.txt`](schemas/azapi_arm_newest.txt), from azapi's bicep-types data
- [`schemas/google_labels.txt`](schemas/google_labels.txt) and [`schemas/google_labels_defaults.txt`](schemas/google_labels_defaults.txt) (those that receive Provider Defaults), from both `hashicorp/google` and `hashicorp/google-beta`
- [`schemas/kubernetes_annotations.txt`](schemas/kubernetes_annotations.txt) and [`schemas/kubernetes_labels.txt`](schemas/kubernetes_labels.txt), from `hashicorp/kubernetes`, plus `kubernetes_manifest`

The first line of each file names the provider version it was generated from (pinned in [`schemas/gen/versions.txt`](schemas/gen/versions.txt)). A weekly job raises the pins to the latest provider versions and regenerates the lists; resource types added in later provider versions are checked from the next plugin release on. Use `exclude` for Supported Types you don't want checked.

## Provider Defaults

Some providers set metadata for every resource on the provider block: aws `default_tags { tags = { ... } }`, google and google-beta `default_labels = { ... }`, azapi `default_tags = { ... }`. A rule for such a provider judges the metadata the resource will actually end up with ([ADR-0005](docs/adr/0005-provider-defaults-merged-into-resource-metadata.md)):

- The provider block is the one named by the resource's `provider` argument (`provider = aws.west` uses the `aws` block with `alias = "west"`), or otherwise the unaliased block named by the resource type's prefix (`provider "aws"`, `provider "google"`, `provider "azapi"`). So a google resource uses `provider "google-beta"` only with `provider = google-beta` or `google-beta.<alias>`.
- Only Supported Types that receive Provider Defaults get them: for aws, the types that also have the computed `tags_all` (listed in `schemas/aws_tags_defaults.txt`); for google, those that also have `effective_labels` (`schemas/google_labels_defaults.txt`); for azapi, the ARM Types that can carry tags. Other Supported Types, such as `aws_inspector_resource_group` or `google_cloud_identity_group`, are judged on their own metadata only.
- Precedence follows the provider. aws and google: the resource's own entry wins over a default with the same key, so a wrong value on the resource is a Violation even if the default is right. azapi: the resource's whole map wins, see [metadata_azapi_tags](#metadata_azapi_tags).
- A wrong default is reported at the resource's `tags`, or at the resource if it has none, since the issue is about what that resource gets.
- Unknown or partly unknown defaults (`default_tags { tags = var.tags }`) work like an unknown `merge()` argument (see [Unknown values](#unknown-values)): known defaults are still checked, and an absent key is Unresolved.
- `ignore_tags` is not read.

When the provider block isn't in the linted module, typically a child module linted with `--recursive`, the caller's defaults can't be seen. By default (`unseen_provider_defaults = "unresolved"`) an absent Required Entry is then Unresolved, with a message saying so. Entries the resource sets itself are still checked (an azapi resource that sets any tags doesn't use the defaults, so it is judged on its own tags alone). Teams that never use Provider Defaults can set `unseen_provider_defaults = "none"` to make them Violations again.

## Unknown values

TFLint can't know every value without a plan: a variable without a default, a resource attribute, and so on. One unknown element makes TFLint treat the whole map as unknown, so the plugin falls back to reading the expression itself:

- a literal `{ ... }` map has each value evaluated on its own,
- `local.NAME` is followed to the local's expression,
- `merge(a, b, ...)` combines its arguments in order, later ones winning.

Each Required Entry is then judged on its own ([ADR-0002](docs/adr/0002-per-entry-unresolved-semantics.md)):

| Situation | Result |
|---|---|
| key present with the expected value | pass |
| key present, value unknown | Unresolved |
| key absent, but an unknown part (e.g. `var.extra` in `merge(local.common, var.extra)`) could supply it | Unresolved |
| key absent, metadata fully known | Violation |
| known correct value, followed by an unknown `merge` argument | pass |
| known wrong value, followed by an unknown `merge` argument | Violation |

A known value is trusted although a later unknown `merge` argument could override it: such overrides are rare, and treating them as Unresolved would make nearly every `merge()` with a variable Unresolved. `merge()` is shallow, so an unknown argument at an outer level of `kubernetes_manifest` or `yamlencode` (`metadata = merge({ annotations = {...} }, var.extra)`) could replace the whole inner map: a key absent from it is Unresolved.

An Unresolved entry is one that can be neither confirmed nor rejected without a plan. It is reported as a separate issue at the `unresolved` severity (default `warning`), never as a Violation, and `unresolved = "ignore"` hides them. Truly dynamic metadata, such as `manifest = jsondecode(var.json)`, stays Unresolved.

## Development

The only supported development setup is the Nix flake dev shell ([ADR-0006](docs/adr/0006-nix-flake-only-development-setup.md)). It needs [Nix](https://nixos.org/download/) with flakes enabled, and gives you Go, tflint, terraform and goreleaser at the versions locked in `flake.lock`, the same ones CI uses:

```sh
nix develop   # a shell with every tool on PATH
```

With [direnv](https://direnv.net/) (and [nix-direnv](https://github.com/nix-community/nix-direnv)), run `direnv allow` once and the shell loads whenever you `cd` into the repo. On Windows, use WSL. Start agents such as `claude` inside the shell so that they get the same tools.

The shell sets `GOTOOLCHAIN=local`, so Go never downloads another toolchain, and `CGO_ENABLED=0`, as it has no C compiler. The `go` line in `go.mod` is only the minimum Go version; `flake.nix` decides the Go actually used. It stays on Go 1.26 (`go_1_26`) for now: `golang.org/x/net` before v0.65.0, which the SDK's gRPC dependency pulls in, doesn't build with Go 1.27 ([#26](https://github.com/UncleSamSwiss/tflint-ruleset-metadata/issues/26) tracks the move). Dependabot updates `flake.lock`; moving to the next NixOS release or Go version is an edit of `flake.nix`.

Inside the shell:

```sh
make test     # unit tests, plus end-to-end tests if tflint is on PATH
make e2e      # end-to-end tests only (e2e/, harness in internal/e2etest)
make build
make install  # build and copy into ~/.tflint.d/plugins
go generate ./schemas  # regenerate the Supported Types lists (uses terraform; needs network access)
```

The `main` ruleset requires the `build` checks (`tool versions`, `ubuntu-latest`, `windows-latest`, `release-snapshot`, `generated schemas`) before a PR can merge; admins can bypass it. Bot PRs merge on their own through GitHub's auto-merge: `.github/workflows/automerge.yml` turns it on for Dependabot PRs, and `scripts/open-bump-pr.sh` for the `bot/bump-providers` PR. PRs that change `.github/workflows/` (the github-actions updates) also need the `AUTOMERGE_TOKEN` secret (see [Secrets](#secrets)).

### Supported Type lists

The lists in `schemas/` are generated from the provider versions pinned in `schemas/gen/versions.txt`, with the dev shell's terraform:

```sh
go generate ./schemas                                  # regenerate for the pinned versions
(cd schemas && go run ./gen -bump -report /tmp/r.md)   # raise the pins to the latest registry versions, regenerate, summarize
scripts/open-bump-pr_test.sh                           # tests for the PR step of the scheduled bump
```

The ARM Type lists come from the bicep-types data that azapi embeds (`internal/azure/generated` in its repository, about 400 MB). The generator streams the source tarball of the pinned azapi release tag from GitHub (about 45 MB) and keeps only the lists; `-bicep <dir>` reads a local copy of that directory instead.

The `bump providers` workflow does the bump every Monday (or on demand via *Run workflow*) and opens or updates a PR on `bot/bump-providers` that lists the added and removed types. Nothing happens when every pin is already the latest version. PRs opened by a workflow don't trigger other workflows, so it dispatches the `build` workflow on the PR branch itself; its checks show on the PR, and the PR merges once they pass.

One-time setup: enable *Settings > Actions > General > Workflow permissions > Allow GitHub Actions to create and approve pull requests*, otherwise the workflow can't open the PR.

To bump a provider by hand, change its version in [`schemas/gen/versions.txt`](schemas/gen/versions.txt) and run `go generate ./schemas`. CI fails if the committed lists don't match the generator.

### Secrets

| Secret | Stored as | Used by | Needed for |
|---|---|---|---|
| `AUTOMERGE_TOKEN` (optional) | Actions secret **and** Dependabot secret | `.github/workflows/automerge.yml` | auto-merging PRs that change `.github/workflows/` |

`AUTOMERGE_TOKEN` is a fine-grained personal access token of a repo admin, with access to this repo and these repository permissions: *Contents*, *Pull requests* and *Workflows*, all read and write (*Metadata* read-only is added automatically). Use a separate token for each tflint ruleset repo, with access to that repo only. It needs both stores because Dependabot-triggered runs only see Dependabot secrets.

- Not set: auto-merge is enabled with `GITHUB_TOKEN`. That works except for PRs that change `.github/workflows/`, which stay open for a manual merge.
- Expired or revoked: `automerge.yml` fails on new Dependabot PRs and none of them auto-merge. Renew the token and set both secrets again, or delete both secrets to fall back to `GITHUB_TOKEN`.

Releases need no secrets: `release.yml` uses only `GITHUB_TOKEN`.

### Releasing

Pushing a tag `vX.Y.Z` (or `vX.Y.Z-rc.N` for a pre-release) builds, attests and publishes a release. The steps, including how to check the release layout locally and that `tflint --init` installs and verifies a release, are in [docs/RELEASING.md](docs/RELEASING.md).

`testdata/e2e/azurerm` is a fixture for running a local build with the real `tflint` binary (`TFLINT_PLUGIN_DIR=<dir with the binary> tflint --init && tflint`).

## License

[MPL-2.0](LICENSE)
