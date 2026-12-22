module "grandchild" {
  source = "./grandchild"
}

resource "azurerm_resource_group" "ok" {
  name = "ok"
  tags = { dir = "modules/child" }
}

resource "azurerm_resource_group" "wrong" {
  name = "wrong"
  tags = { dir = "wrong" }
}
