# Azure tag keys are matched case-sensitively

Azure treats tag names as case-insensitive (`Project` and `project` are the same tag). `metadata_azurerm_tags` still matches keys exactly, like every other rule. This is deliberate: one simple matching rule for every Metadata Kind, and it pushes teams to standardise on a single casing instead of having `Project`, `project` and `PROJECT` side by side. Please don't "fix" this to match Azure's behaviour without revisiting this decision.
