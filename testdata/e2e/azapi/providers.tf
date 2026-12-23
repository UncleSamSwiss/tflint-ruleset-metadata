provider "azapi" {
  default_tags = { project = "MyProject" }
}

provider "azapi" {
  alias        = "west"
  default_tags = { project = "West" }
}
