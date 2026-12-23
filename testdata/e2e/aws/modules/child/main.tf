resource "aws_s3_bucket" "ok" {
  tags = { project = "MyProject", dir = "modules/child" }
}

resource "aws_s3_bucket" "wrong_dir" {
  tags = { project = "MyProject", dir = "." }
}
