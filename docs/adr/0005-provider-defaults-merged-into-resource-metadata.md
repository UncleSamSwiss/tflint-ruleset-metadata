# Provider Defaults count as the resource's own metadata

The aws, google and azapi providers can set Provider Defaults (`default_tags`, `default_labels`) on the provider block. Many teams put most or all of their Required Entries there, so a rule that read only the resource's own attribute would report a Violation on nearly every resource.

We considered checking the provider block in a separate rule, instead of or alongside the resource rule. We rejected that. A provider-block rule misses resources that never receive Provider Defaults (in the AWS schema, `tags` without `tags_all`; in Google's, `labels` without `effective_labels`; azapi types whose ARM schema has no writable `tags`). It also misses resources that override a default with a wrong value, and teams that don't use defaults at all. Having both rules would double the number of rules for each provider.

Instead, the resource rule judges the metadata the resource will actually end up with:

- The provider block is the one named by the resource's `provider` argument, or otherwise the unaliased block for its type prefix.
- Provider Defaults are merged only into Supported Types that the provider schema shows receive them.
- Precedence follows the provider: aws and google merge per key, with the resource's value winning; azapi uses its defaults only when the resource sets no tags at all, either top-level or in `body`.
- A Provider Default whose value is unknown makes the metadata Incomplete, as in ADR-0002.

**When the provider block isn't in the linted module** (typically a child module linted on its own), the caller's defaults can't be seen. A Required Entry that is absent is then Unresolved by default, not a Violation. The `unseen_provider_defaults` option (`"unresolved"` or `"none"`, set in the plugin block or per rule) lets teams that never use defaults turn these back into Violations.

## Consequences

Teams that rely on Provider Defaults get correct results in root modules, but only warnings (Unresolved) in child modules linted on their own, unless they set `unseen_provider_defaults = "none"`. Rule logic now depends on configuration outside the resource block, so each adapter for these providers has to resolve the provider block and know that provider's precedence semantics.
