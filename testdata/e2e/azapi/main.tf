variable "arm_type" {
  type = string
}

# Top-level tags with a wrong value.
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  name = "rg"
  tags = { project = "Other" }
}

# body.tags, ARM Type in another case: correct.
resource "azapi_resource" "vnet" {
  type = "microsoft.network/VIRTUALNETWORKS@2024-05-01"
  name = "vnet"
  body = {
    properties = { addressSpace = { addressPrefixes = ["10.0.0.0/16"] } }
    tags       = { project = "MyProject" }
  }
}

# Subnets can't carry tags: skipped.
resource "azapi_resource" "subnet" {
  type      = "Microsoft.Network/virtualNetworks/subnets@2024-05-01"
  name      = "subnet"
  parent_id = azapi_resource.vnet.id
  body = {
    properties = { addressPrefix = "10.0.0.0/24" }
  }
}

# An api-version newer than the plugin's data: judged by the newest known one, so it
# receives the default_tags, here of the aliased provider block (wrong project).
resource "azapi_resource" "future" {
  type     = "Microsoft.Resources/resourceGroups@2099-01-01"
  name     = "future"
  provider = azapi.west
}

# The ARM Type isn't known without a plan, and no tags are set: Unresolved.
resource "azapi_resource" "generic" {
  type = var.arm_type
  name = "generic"
}

# No tags: project comes from default_tags.
resource "azapi_resource" "defaults" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  name = "defaults"
}

# body.tags replace default_tags as a whole, so project is missing.
resource "azapi_resource" "own" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  name = "own"
  body = {
    tags = { owner = "me" }
  }
}

module "child" {
  source = "./modules/child"
}
