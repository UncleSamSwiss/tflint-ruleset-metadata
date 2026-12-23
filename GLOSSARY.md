# tflint-ruleset-metadata

A TFLint plugin that requires specific metadata entries on Terraform resources, such as Azure tags and Kubernetes annotations and labels.

## Metadata

**Metadata**:
The key/value map a resource carries for identification, such as Azure tags or Kubernetes annotations and labels.
_Avoid_: Tags (as the general term), attributes

**Metadata Kind**:
One kind of metadata: tags, annotations or labels. Each rule checks exactly one Metadata Kind for one provider.

**Supported Type**:
A resource type whose provider schema can carry a given Metadata Kind. Only Supported Types are checked.
_Avoid_: Taggable type

**Excluded Type**:
A Supported Type that the user has explicitly told a rule to skip.
_Avoid_: Exempt type, ignored type

**ARM Type**:
The Azure resource type an azapi resource manages, given by its `type` argument as `<namespace>/<type>@<api-version>`. Whether an ARM Type can carry tags depends on its api-version. An azapi resource is checked only when its ARM Type can carry tags and isn't excluded.
_Avoid_: Resource type (that's the Terraform type, such as `azapi_resource`)

**Provider Default**:
A metadata entry that a provider configuration adds to the resources it manages, such as AWS `default_tags` or Google `default_labels`. The resource's own metadata takes precedence: per key for AWS and Google, and as a whole for azapi, where a resource that sets any tags gets no Provider Defaults at all.
_Avoid_: Default tag (as the general term), inherited tag

## Requirements

**Required Entry**:
A key and its expected value that every checked resource's metadata must contain.
_Avoid_: Required tag, mandatory label

**Wildcard Value**:
The expected value `*`, meaning the key must be present but any value is accepted.

**Placeholder**:
A `{{ name }}` token in an expected value, replaced with a value computed for the resource's module before comparison.
_Avoid_: Template, variable

**Violation**:
A Required Entry that is definitely not satisfied: its key is absent from fully known metadata, or its value differs from the expected value.
_Avoid_: Failure, error (that's a severity)

**Unresolved**:
A Required Entry whose presence or value cannot be determined without running a plan, so it can be neither confirmed nor rejected.
_Avoid_: Unknown (on its own), dynamic

## Locations

**Repo Root**:
The nearest ancestor directory that contains `.git`.

**Base Directory**:
The directory, relative to the Repo Root unless given as an absolute path, that Module Directories are measured from.
_Avoid_: Root, root dir

**Module Directory**:
The path of the module being linted, relative to the Base Directory and written with forward slashes; `.` for the Base Directory itself. It is the value of the `{{ module_dir }}` Placeholder.
_Avoid_: Module path

**Outside Module**:
A module whose directory is not inside the Base Directory, so it has no Module Directory.
