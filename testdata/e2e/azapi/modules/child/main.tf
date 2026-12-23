# The caller's default_tags aren't visible here: Unresolved by default.
resource "azapi_resource" "defaults" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  name = "defaults"
}

# Tags set: the caller's default_tags wouldn't be used anyway.
resource "azapi_resource" "tagged" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  name = "tagged"
  tags = { project = "MyProject" }
}
