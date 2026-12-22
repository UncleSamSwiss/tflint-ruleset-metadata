terraform {
  required_providers {
    kubectl = {
      source = "alekc/kubectl"
    }
  }
}

variable "name" {
  type = string
}

resource "kubectl_manifest" "heredoc_ok" {
  yaml_body = <<-YAML
    ---
    apiVersion: v1
    kind: ConfigMap
    metadata:
      name: ok
      annotations:
        example.com/dir: alekc
      labels:
        team: platform
    ---
  YAML
}

resource "kubectl_manifest" "yamlencode_partly_unknown" {
  yaml_body = yamlencode({
    apiVersion = "v1"
    kind       = "ConfigMap"
    metadata = {
      name        = var.name
      annotations = { "example.com/dir" = "wrong" }
      labels      = { team = var.name }
    }
  })
}

resource "kubectl_manifest" "two_documents" {
  yaml_body = <<-YAML
    kind: ConfigMap
    ---
    kind: Secret
  YAML
}

resource "kubectl_manifest" "invalid" {
  yaml_body = "metadata: [unclosed"
}
