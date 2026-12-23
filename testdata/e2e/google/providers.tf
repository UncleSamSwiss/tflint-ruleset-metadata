provider "google" {
  default_labels = { project = "myproject" }
}

provider "google" {
  alias          = "eu"
  default_labels = { project = "eu" }
}

provider "google-beta" {
  default_labels = { project = "beta" }
}
