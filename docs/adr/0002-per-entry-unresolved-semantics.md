# Each Required Entry is judged on its own; known values are trusted

TFLint makes a whole map unknown when any one element is unknown. The plugin therefore judges each Required Entry separately, against whatever parts of the metadata can be resolved:

- the key is present with the expected value: pass
- the key is present but its value is unknown: Unresolved
- the key is absent, but an unknown part (e.g. `var.extra` in `merge(local.common, var.extra)`) could supply it: Unresolved
- the key is absent and the metadata is fully known: Violation

A known value is **trusted even if a later unknown `merge` argument could override it**: a correct value passes, and a wrong value (`merge({ project = "Wrong" }, var.extra)`) is a Violation. That override is possible, because later arguments win, but it is rare. Treating either case as Unresolved would make nearly every `merge()` with a variable Unresolved, and the Unresolved diagnostic would become noise.

This applies at every level of a nested path such as `manifest.metadata.annotations`. `merge()` is shallow, so an unknown argument at an outer level (`metadata = merge({ annotations = {...} }, var.extra)`) could replace the whole inner map: a key absent from it is Unresolved, while the keys it does contain are trusted like any other known value.

## Consequences

The plugin never reports a Violation for a key that an unknown part could still supply. It can, however, report a false Violation for a wrong value that an unknown later `merge` argument overrides, and miss a wrong value that such an argument introduces over a correct one.
