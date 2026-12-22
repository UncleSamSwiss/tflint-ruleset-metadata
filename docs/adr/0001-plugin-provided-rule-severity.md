# Rules accept their own `severity` option

TFLint core has no way to change a rule's severity in config. The maintainers declined it and left it to plugins ([terraform-linters/tflint#771](https://github.com/terraform-linters/tflint/pull/771)), and rulesets such as `tflint-ruleset-azurerm` hard-code their severity. We still give each rule a `severity = "error" | "warning" | "notice"` option, defaulting to `error`, next to `unresolved` (default `warning`). Each rule reports two classes of issue, Violations and Unresolved entries. Making only one of them configurable would be inconsistent, and with a fixed severity `unresolved = "warning"` would mean little. The plugin sets the severity of each issue it emits, which the SDK allows because the rule's severity travels with each issue.

## Considered Options

- **Fixed severity (the TFLint convention)**, with users relying on `--minimum-failure-severity`. Rejected because Violations and Unresolved entries could then not be told apart.
- **One rule per severity.** Rejected because it doubles the rule count.
