variable "labels" {}

# Correct: dir on the resource, project from default_labels.
resource "google_storage_bucket" "ok" {
  labels = { dir = "." }
}

# No labels; effective_labels and terraform_labels are computed and never read.
resource "google_storage_bucket" "missing" {
  effective_labels = { project = "myproject", dir = "." }
}

# Wrong value on the resource overrides the correct default.
resource "google_pubsub_topic" "wrong" {
  labels = { project = "other", dir = "." }
}

# Unknown map: Unresolved, except project from default_labels.
resource "google_storage_bucket" "unknown" {
  labels = var.labels
}

# google-beta is used only through the provider argument; its default is wrong.
resource "google_api_gateway_api" "beta" {
  provider = google-beta
  labels   = { dir = "." }
}

# The aliased google block's default_labels have the wrong project.
resource "google_storage_bucket" "eu" {
  provider = google.eu
  labels   = { dir = "." }
}

# Doesn't receive Provider Defaults (no effective_labels): judged on its own labels.
resource "google_cloud_identity_group" "own" {
  labels = { dir = "." }
}

# Excluded Type.
resource "google_compute_instance" "excluded" {
}

# A labels block: not a Supported Type.
resource "google_deployment_manager_deployment" "d" {
  labels {
    key   = "project"
    value = "other"
  }
}

module "child" {
  source = "./modules/child"
}
