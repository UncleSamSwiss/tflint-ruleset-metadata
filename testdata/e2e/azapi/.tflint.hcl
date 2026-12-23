plugin "terraform" {
  enabled = false
}

plugin "metadata" {
  enabled = true
}

rule "metadata_azapi_tags" {
  enabled  = true
  required = { project = "MyProject" }
}
