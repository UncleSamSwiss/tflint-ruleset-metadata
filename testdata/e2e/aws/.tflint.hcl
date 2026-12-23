plugin "terraform" {
  enabled = false
}

plugin "metadata" {
  enabled = true
}

rule "metadata_aws_tags" {
  enabled  = true
  required = { project = "MyProject", dir = "{{ module_dir }}" }
  exclude  = ["aws_instance"]
}
