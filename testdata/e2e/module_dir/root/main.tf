module "child" {
  source = "./modules/child"
}

resource "azurerm_resource_group" "ok" {
  name = "ok"
  tags = { dir = "." }
}

resource "azurerm_resource_group" "wrong" {
  name = "wrong"
  tags = { dir = "wrong" }
}
