# Remote state configuration for the dev environment.
#
# BOOTSTRAP REQUIRED: The S3 bucket and DynamoDB table must exist before
# running `terraform init`. Create them once with:
#
#   aws s3api create-bucket \
#     --bucket goplatform-terraform-state \
#     --region us-east-1 \
#     --create-bucket-configuration LocationConstraint=us-east-1
#
#   aws s3api put-bucket-versioning \
#     --bucket goplatform-terraform-state \
#     --versioning-configuration Status=Enabled
#
#   aws s3api put-bucket-encryption \
#     --bucket goplatform-terraform-state \
#     --server-side-encryption-configuration \
#       '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"aws:kms"}}]}'
#
#   aws dynamodb create-table \
#     --table-name goplatform-terraform-locks \
#     --attribute-definitions AttributeName=LockID,AttributeType=S \
#     --key-schema AttributeName=LockID,KeyType=HASH \
#     --billing-mode PAY_PER_REQUEST \
#     --region us-east-1
#
# Alternatively, run the bootstrap script:
#   bash deploy/terraform/scripts/bootstrap-state.sh
#
# State is isolated per environment via the `key` prefix.

terraform {
  backend "s3" {
    bucket         = "goplatform-terraform-state"
    key            = "dev/terraform.tfstate"
    region         = "us-east-1"
    dynamodb_table = "goplatform-terraform-locks"
    encrypt        = true
  }
}
