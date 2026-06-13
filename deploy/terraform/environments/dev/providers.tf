provider "aws" {
  region = var.aws_region

  # default_tags apply to every AWS resource created by this provider in this
  # environment, complementing per-module tags.
  default_tags {
    tags = {
      project     = var.project
      environment = "dev"
      owner       = var.owner
      "managed-by" = "terraform"
      repo        = "github.com/jahidul-mallick/go-microservices-production-template"
    }
  }
}

provider "random" {}
provider "tls" {}
