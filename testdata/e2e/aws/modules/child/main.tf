resource "aws_s3_bucket" "ok" {
  tags = { project = "MyProject", dir = "modules/child" }
}

resource "aws_s3_bucket" "wrong_dir" {
  tags = { project = "MyProject", dir = "." }
}

# The caller's default_tags aren't visible here: Unresolved by default.
resource "aws_s3_bucket" "defaults" {
  tags = { dir = "modules/child" }
}
