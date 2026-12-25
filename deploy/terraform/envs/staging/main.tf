# Staging: production's shape at a smaller size. Two of each task that
# production has several of, a standby database and a Redis replica so that
# a failover can be rehearsed here before it happens there, and the same
# pool sizes as production so that what is measured here means something.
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
    key          = "maach/staging/terraform.tfstate"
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
      session_name = "terraform-maach-staging"
    }
  }

  default_tags {
    tags = {
      Project     = "maach"
      Environment = "staging"
      ManagedBy   = "terraform"
    }
  }
}

module "maach" {
  source = "../../modules/environment"

  environment     = "staging"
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

  # Network: two zones, one NAT gateway between them.
  vpc_cidr           = "10.20.0.0/16"
  az_count           = 2
  single_nat_gateway = true

  api_cpu       = 1024
  api_memory    = 2048
  api_min_count = 2
  api_max_count = 4
  # Half of the 2-vCPU task the default was worked out for.
  api_requests_per_target = 18000

  worker_count  = 1
  worker_cpu    = 256
  worker_memory = 512

  web_cpu       = 512
  web_memory    = 1024
  web_min_count = 2
  web_max_count = 4

  # Database: db.t4g.medium has 4 GiB, for which RDS's formula gives at most
  # 450 connections; 400 is set. At most 4 API tasks, 8 during a release,
  # x (14 + 6), plus 2 workers x 10, is 180 of the 390 left after 10 are
  # kept back.
  db_instance_class        = "db.t4g.medium"
  db_max_connections       = 400
  db_allocated_storage     = 20
  db_max_allocated_storage = 100
  db_multi_az              = true
  db_backup_retention_days = 7
  db_deletion_protection   = false

  redis_node_type = "cache.t4g.small"
  redis_replicas  = 1

  secret_recovery_window_days = 7
  alb_deletion_protection     = false

  log_retention_days            = 30
  alb_access_log_retention_days = 30
}
