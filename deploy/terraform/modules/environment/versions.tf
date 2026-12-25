terraform {
  # 1.11 for write-only arguments and ephemeral resources: they are how the
  # Redis token and the connection strings pass through Terraform without
  # being written to its state (secrets.tf).
  required_version = ">= 1.11"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 6.0, < 7.0"
    }
  }
}
