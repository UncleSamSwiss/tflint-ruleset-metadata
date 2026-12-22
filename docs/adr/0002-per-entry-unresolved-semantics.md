# Each Required Entry is judged on its own; the plugin never guesses at a Violation

TFLint makes a whole map unknown when any one element is unknown. The plugin therefore judges each Required Entry separately, against whatever parts of the metadata can be resolved:

- the key is present with the expected value: pass
- the key is present but its value is unknown: Unresolved
- the key is absent, but an unknown part (e.g. `var.extra` in `merge(local.common, var.extra)`) could supply it: Unresolved
- the key is absent and the metadata is fully known: Violation

A known, correct value **passes even if a later unknown `merge` argument could override it**. That override is possible, because later arguments win, but it is rare. Treating it as Unresolved would make nearly every `merge()` with a variable Unresolved, and the Unresolved diagnostic would become noise.

## Consequences

The plugin never reports a false Violation. It can, however, miss a value that an unknown later `merge` argument overrides.
