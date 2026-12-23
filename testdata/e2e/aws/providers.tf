provider "aws" {
  default_tags {
    tags = { project = "MyProject" }
  }
}

provider "aws" {
  alias = "west"
  default_tags {
    tags = { project = "West" }
  }
}
