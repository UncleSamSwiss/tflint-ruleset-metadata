plugin "terraform" {
  enabled = false
}

plugin "metadata" {
  enabled  = true
  base_dir = "root"
}

rule "metadata_azurerm_tags" {
  enabled  = true
  required = { dir = "{{ module_dir }}" }
}
