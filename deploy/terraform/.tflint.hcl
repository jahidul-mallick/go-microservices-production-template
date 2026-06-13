# .tflint.hcl — TFLint configuration for go-microservices-production-template Terraform code.
# Run: tflint --recursive from deploy/terraform/
# Install plugins once: tflint --init

plugin "aws" {
  enabled = true
  version = "0.34.0"
  source  = "github.com/terraform-linters/tflint-ruleset-aws"
}

# ── Core rules ────────────────────────────────────────────────────────────────
rule "terraform_deprecated_index" {
  enabled = true
}

rule "terraform_unused_declarations" {
  enabled = true
}

rule "terraform_comment_syntax" {
  enabled = true
}

rule "terraform_documented_outputs" {
  enabled = true
}

rule "terraform_documented_variables" {
  enabled = true
}

rule "terraform_typed_variables" {
  enabled = true
}

rule "terraform_naming_convention" {
  enabled = true

  # Enforce snake_case for all identifiers
  variable {
    format = "snake_case"
  }
  output {
    format = "snake_case"
  }
  resource {
    format = "snake_case"
  }
  module {
    format = "snake_case"
  }
  data {
    format = "snake_case"
  }
}

rule "terraform_required_version" {
  enabled = true
}

rule "terraform_required_providers" {
  enabled = true
}

# ── AWS-specific rules ────────────────────────────────────────────────────────
rule "aws_resource_missing_tags" {
  enabled = true
  tags    = ["project", "environment", "owner", "managed-by"]
}

rule "aws_instance_invalid_type" {
  enabled = true
}

rule "aws_db_instance_invalid_type" {
  enabled = true
}

rule "aws_elasticache_cluster_invalid_type" {
  enabled = true
}
