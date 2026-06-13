provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      project     = var.project
      environment = "prod"
      owner       = var.owner
      "managed-by" = "terraform"
      repo        = "github.com/jahidul-mallick/go-microservices-production-template"
      # Additional compliance tags.
      data-classification = "production"
    }
  }
}

provider "random" {}
provider "tls" {}
