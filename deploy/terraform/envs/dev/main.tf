# Dev: the whole system at the smallest size that still is the whole system.
# One of each task, the smallest database and Redis, one NAT gateway, no
# standby anywhere. It is for trying a release and the deployment itself, and
# can be destroyed and made again (deploy/README.md).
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
    key          = "maach/dev/terraform.tfstate"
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
      session_name = "terraform-maach-dev"
    }
  }

  default_tags {
    tags = {
      Project     = "maach"
      Environment = "dev"
      ManagedBy   = "terraform"
    }
  }
}

module "maach" {
  source = "../../modules/environment"

  environment     = "dev"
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
  vpc_cidr           = "10.10.0.0/16"
  az_count           = 2
  single_nat_gateway = true

  # Tasks: half a processor each, on Spot. A task taken away is replaced.
  fargate_spot = true

  api_cpu       = 512
  api_memory    = 1024
  api_min_count = 1
  api_max_count = 2
  # A quarter of the 2-vCPU task the default was worked out for.
  api_requests_per_target = 9000

  worker_count  = 1
  worker_cpu    = 256
  worker_memory = 512

  web_cpu       = 512
  web_memory    = 1024
  web_min_count = 1
  web_max_count = 2

  # Database: db.t4g.micro has 1 GiB, for which RDS's formula gives at most
  # 112 connections and in practice fewer; 80 is set. The pools are turned
  # down to fit: at most 2 API tasks, 4 during a release, x (6 + 3), plus
  # 2 workers x 4, is 44 of the 70 left after 10 are kept back.
  db_instance_class               = "db.t4g.micro"
  db_max_connections              = 80
  db_max_conns                    = 6
  db_browse_conns                 = 3
  db_worker_conns                 = 4
  db_allocated_storage            = 20
  db_max_allocated_storage        = 50
  db_multi_az                     = false
  db_backup_retention_days        = 1
  db_deletion_protection          = false
  db_enhanced_monitoring_interval = 0

  redis_node_type = "cache.t4g.micro"
  redis_replicas  = 0

  # Everything here may be deleted, at once and with what it holds.
  secret_recovery_window_days = 0
  force_destroy_buckets       = true
  alb_deletion_protection     = false

  log_retention_days            = 14
  alb_access_log_retention_days = 14
}
