plugin "terraform" {
  enabled = false
}

plugin "metadata" {
  enabled = true
}

rule "metadata_kubectl_annotations" {
  enabled  = true
  required = { "example.com/dir" = "{{ module_dir }}" }
}

rule "metadata_kubectl_labels" {
  enabled    = true
  required   = { team = "platform" }
  unresolved = "error"
}
