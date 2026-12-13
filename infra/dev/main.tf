# Nulldevice dev foundations: budgets, a private network, the CI role.

terraform {
  required_version = ">= 1.10.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0"
    }
  }
  backend "s3" {
    # bucket is passed at init time (scripts/tf.sh); it is not committed.
    key          = "dev/terraform.tfstate"
    region       = "us-east-2"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region = var.region
  default_tags {
    tags = local.tags
  }
}

locals {
  name = "nulldevice"
  tags = {
    Project = "nulldevice"
    Env     = var.env
    Owner   = "fleet"
  }
}

data "aws_caller_identity" "current" {}
data "aws_partition" "current" {}
