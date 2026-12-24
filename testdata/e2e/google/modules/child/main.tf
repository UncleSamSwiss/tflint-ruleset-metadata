resource "google_storage_bucket" "ok" {
  labels = { project = "myproject", dir = "modules/child" }
}

resource "google_storage_bucket" "wrong_dir" {
  labels = { project = "myproject", dir = "." }
}

# The caller's default_labels aren't visible here: Unresolved by default.
resource "google_storage_bucket" "defaults" {
  labels = { dir = "modules/child" }
}

# Likewise for google-beta.
resource "google_storage_bucket" "beta" {
  provider = google-beta
  labels   = { dir = "modules/child" }
}
