resource "azurerm_resource_group" "ok" {
  name     = "ok"
  location = "westeurope"
  tags     = { project = "MyProject", owner = "" }
}

resource "azurerm_resource_group" "missing" {
  name     = "missing"
  location = "westeurope"
}

resource "azurerm_storage_account" "wrong" {
  count = 2
  name  = "wrong${count.index}"
  tags  = { project = "Other", owner = "me" }
}

# tflint-ignore: metadata_azurerm_tags
resource "azurerm_storage_account" "ignored" {
  name = "ignored"
}

resource "azurerm_role_assignment" "unsupported" {
  scope = "x"
}
