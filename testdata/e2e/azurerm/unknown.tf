# Values TFLint can't fully evaluate (literal fallback and Unresolved entries).

variable "unset" {
  type = string
}

variable "extra" {
  type = map(string)
}

locals {
  common = { project = "MyProject", env = var.unset }
  wrong  = { project = "Other", owner = "me", env = var.unset }
}

# Pass: owner is known, the unknown env doesn't matter.
resource "azurerm_resource_group" "partial_literal" {
  name     = "partial"
  location = "westeurope"
  tags     = { project = "MyProject", owner = "me", env = var.unset }
}

# Violation (project) at the reference.
resource "azurerm_resource_group" "local_wrong" {
  name     = "local"
  location = "westeurope"
  tags     = local.wrong
}

# Pass: later merge arguments win.
resource "azurerm_resource_group" "merge_literal" {
  name     = "merge"
  location = "westeurope"
  tags     = merge(local.wrong, { project = "MyProject" })
}

# Unresolved owner: var.extra could supply it. project passes.
resource "azurerm_resource_group" "merge_unknown" {
  name     = "merge_unknown"
  location = "westeurope"
  tags     = merge(local.common, var.extra)
}

# Unresolved project (value unknown), owner passes.
resource "azurerm_resource_group" "value_unknown" {
  name     = "value_unknown"
  location = "westeurope"
  tags     = { project = var.unset, owner = "me" }
}

# Unresolved project and owner.
resource "azurerm_resource_group" "fully_unknown" {
  name     = "fully_unknown"
  location = "westeurope"
  tags     = var.extra
}
