provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      project     = var.project
      environment = "staging"
      owner       = var.owner
      "managed-by" = "terraform"
      repo        = "github.com/jahidul-mallick/go-microservices-production-template"
    }
  }
}

provider "random" {}
provider "tls" {}
