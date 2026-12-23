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

# An api-version newer than the plugin's data: judged by the newest known one.
resource "azapi_resource" "future" {
  type = "Microsoft.Resources/resourceGroups@2099-01-01"
  name = "future"
}

# The ARM Type isn't known without a plan, and no tags are set: Unresolved.
resource "azapi_resource" "generic" {
  type = var.arm_type
  name = "generic"
}
