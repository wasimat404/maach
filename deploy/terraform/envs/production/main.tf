# Production. Meant for an AWS account of its own: give assume_role_arn a
# role in that account, and keep its state in a bucket there too.
#
#   terraform init -backend-config=backend.hcl
#
# backend.hcl names the state bucket and is not in git (backend.hcl.example).

terraform {
  required_version = ">= 1.11"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.75.0"
    }
  }

  # Each environment has a state of its own, under its own key, locked by a
  # lock file beside it in the bucket.
  backend "s3" {
    key          = "maach/production/terraform.tfstate"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region              = "ap-south-1"
  allowed_account_ids = [var.aws_account_id]

  dynamic "assume_role" {
    for_each = var.assume_role_arn == null ? [] : [var.assume_role_arn]

    content {
      role_arn     = assume_role.value
      session_name = "terraform-maach-production"
    }
  }

  default_tags {
    tags = {
      Project     = "maach"
      Environment = "production"
      ManagedBy   = "terraform"
    }
  }
}

module "maach" {
  source = "../../modules/environment"

  environment     = "production"
  domain_name     = var.domain_name
  certificate_arn = var.certificate_arn
  route53_zone_id = var.route53_zone_id

  api_image_tag    = var.api_image_tag
  web_image_tag    = var.web_image_tag
  services_running = var.services_running
  secrets_version  = var.secrets_version
  vapid_subject    = var.vapid_subject
  page_emails      = var.page_emails
  ticket_emails    = var.ticket_emails

  # Network: three zones, a NAT gateway in each. With two zones, losing one
  # loses half the tasks and the other half has to carry everything, so the
  # service must run at twice what it needs. With three, losing one loses a
  # third. The price is one more NAT gateway than two zones would need.
  vpc_cidr           = "10.30.0.0/16"
  az_count           = 3
  single_nat_gateway = false

  # Two processors each, the size the capacity was measured at
  # (docs/audit/PERFORMANCE_REPORT.md): about 1,900 browsing requests a
  # second per task before it turns requests away. Three to start with, one
  # per zone; twelve at most.
  api_cpu       = 2048
  api_memory    = 4096
  api_min_count = 3
  api_max_count = 12

  worker_count = 2

  web_min_count = 3
  web_max_count = 6

  # Database: db.m6g.large has 8 GiB, for which RDS's formula gives at most
  # 901 connections; 800 is set. At most 12 API tasks, 24 during a release,
  # x (14 + 6), plus 4 workers x 10, is 520 of the 790 left after 10 are
  # kept back. Raising api_max_count past 18 fails the plan.
  db_instance_class        = "db.m6g.large"
  db_max_connections       = 800
  db_allocated_storage     = 100
  db_max_allocated_storage = 500
  db_multi_az              = true
  db_backup_retention_days = 14
  db_deletion_protection   = true
  db_read_replica_count    = var.db_read_replica_count

  redis_node_type = "cache.m7g.large"
  redis_replicas  = 1

  waf_enabled = true

  secret_recovery_window_days = 30
  alb_deletion_protection     = true

  log_retention_days            = 90
  alb_access_log_retention_days = 90
}
