plugin "terraform" {
  enabled = false
}

plugin "metadata" {
  enabled = true
}

rule "metadata_google_labels" {
  enabled  = true
  required = { project = "myproject", dir = "{{ module_dir }}" }
  exclude  = ["google_compute_instance"]
}
