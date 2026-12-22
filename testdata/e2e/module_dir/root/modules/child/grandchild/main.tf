resource "azurerm_resource_group" "ok" {
  name = "ok"
  tags = { dir = "modules/child/grandchild" }
}

resource "azurerm_resource_group" "wrong" {
  name = "wrong"
  tags = { dir = "wrong" }
}
