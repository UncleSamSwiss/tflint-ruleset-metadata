plugin "terraform" {
  enabled = false
}

plugin "metadata" {
  enabled = true
}

rule "metadata_kubernetes_annotations" {
  enabled  = true
  required = { "example.com/project" = "MyProject" }
  severity = "warning"
}

rule "metadata_kubernetes_labels" {
  enabled    = true
  required   = { project = "MyProject", dir = "{{ module_dir }}" }
  severity   = "notice"
  unresolved = "error"
}
