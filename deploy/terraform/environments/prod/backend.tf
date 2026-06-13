# Remote state for the prod environment.
# S3 bucket and DynamoDB table bootstrapped separately — see dev/backend.tf comments.
#
# Consider enabling S3 Object Lock on the state bucket for prod to prevent
# accidental or malicious deletion of state history.

terraform {
  backend "s3" {
    bucket         = "goplatform-terraform-state"
    key            = "prod/terraform.tfstate"
    region         = "us-east-1"
    dynamodb_table = "goplatform-terraform-locks"
    encrypt        = true
  }
}
