terraform {
  required_providers {
    kubectl = {
      source = "gavinbunney/kubectl"
    }
  }
}

resource "kubectl_manifest" "yamlencode_ok" {
  yaml_body = yamlencode({
    metadata = {
      annotations = { "example.com/dir" = "gavinbunney" }
      labels      = { team = "platform" }
    }
  })
}

resource "kubectl_manifest" "heredoc_wrong" {
  yaml_body = <<-YAML
    metadata:
      annotations:
        example.com/dir: wrong
  YAML
}
