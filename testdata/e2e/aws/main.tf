variable "owner" {}

locals {
  common = { project = "MyProject", owner = var.owner }
}

# Correct: merge() of a local and a literal (project also comes from default_tags).
resource "aws_s3_bucket" "ok" {
  tags = merge(local.common, { dir = "." })
}

# No tags at all: project comes from default_tags; tags_all is computed and never read.
resource "aws_s3_bucket" "missing" {
  tags_all = { project = "MyProject", dir = "." }
}

# Wrong value.
resource "aws_vpc" "wrong" {
  tags = { project = "Other", dir = "." }
}

# Unknown map: Unresolved, except project from default_tags.
resource "aws_iam_role" "unknown" {
  tags = var.owner
}

# Excluded Type.
resource "aws_instance" "excluded" {
}

# List-shaped tags: not a Supported Type.
resource "aws_autoscaling_group" "asg" {
  tag {
    key                 = "project"
    value               = "Other"
    propagate_at_launch = true
  }
}

# The aliased provider block's default_tags have the wrong project.
resource "aws_s3_bucket" "west" {
  provider = aws.west
  tags     = { dir = "." }
}

# Doesn't receive Provider Defaults (no tags_all): judged on its own tags.
resource "aws_inspector_resource_group" "own" {
  tags = { dir = "." }
}

module "child" {
  source = "./modules/child"
}
