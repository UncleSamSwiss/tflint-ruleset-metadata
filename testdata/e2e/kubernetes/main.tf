resource "kubernetes_namespace_v1" "ok" {
  metadata {
    name        = "ok"
    annotations = { "example.com/project" = "MyProject" }
    labels      = { project = "MyProject", dir = "." }
  }
}

resource "kubernetes_namespace_v1" "missing" {
  metadata {
    name = "missing"
  }
}

# tflint-ignore: metadata_kubernetes_labels
resource "kubernetes_config_map_v1" "labels_ignored" {
  metadata {
    name        = "labels-ignored"
    annotations = { "example.com/project" = "Other" }
  }
}

# tflint-ignore: metadata_kubernetes_annotations
resource "kubernetes_secret_v1" "annotations_ignored" {
}

resource "kubernetes_manifest" "literal" {
  manifest = {
    apiVersion = "v1"
    kind       = "ConfigMap"
    metadata = {
      name        = "literal"
      annotations = merge({ "example.com/project" = "Other" }, { extra = "x" })
      labels      = { project = "MyProject", dir = "wrong" }
    }
  }
}

variable "json" {
  type = string
}

resource "kubernetes_manifest" "dynamic" {
  manifest = jsondecode(var.json)
}

# Not checked: these manage metadata of other objects.
resource "kubernetes_labels" "managed" {
  api_version = "v1"
  kind        = "ConfigMap"
  metadata {
    name = "x"
  }
  labels = { project = "Other" }
}
