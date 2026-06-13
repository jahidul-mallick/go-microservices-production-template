# Remote state for the staging environment.
# S3 bucket and DynamoDB table bootstrapped separately — see dev/backend.tf comments.

terraform {
  backend "s3" {
    bucket         = "goplatform-terraform-state"
    key            = "staging/terraform.tfstate"
    region         = "us-east-1"
    dynamodb_table = "goplatform-terraform-locks"
    encrypt        = true
  }
}
