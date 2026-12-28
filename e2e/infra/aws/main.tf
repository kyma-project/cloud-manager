terraform {
  # Backend variables require early evaluation, available since OpenTofu 1.8.
  # This stack is intentionally not compatible with HashiCorp Terraform.
  required_version = ">= 1.8"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 3.3"
    }
  }

  backend "gcs" {
    bucket = var.state_gcs_bucket
    prefix = var.state_gcs_prefix
  }
}

# Credentials are taken from the environment (AWS_PROFILE, ...). IAM is global, region is irrelevant.
provider "aws" {
  region              = "us-east-1"
  allowed_account_ids = [var.aws_account_id]

  default_tags {
    tags = {
      org     = "Kyma"
      team    = "Phoenix"
      purpose = "e2e"
    }
  }
}

provider "kubernetes" {
  config_path = pathexpand(var.garden_kubeconfig_path)
}
