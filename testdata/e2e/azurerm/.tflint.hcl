plugin "terraform" {
  enabled = false
}

plugin "metadata" {
  enabled = true
}

rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject", owner = "*" }
  severity = "warning"
}
