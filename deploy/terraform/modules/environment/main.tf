# One whole MAACH environment: network, load balancer, the three services,
# database, Redis, buckets, secrets, logs, metrics and alarms. The roots under
# envs/ call this once each with their own sizes; nothing is shared between
# two environments.

data "aws_caller_identity" "current" {}
data "aws_region" "current" {}
data "aws_partition" "current" {}

data "aws_availability_zones" "available" {
  state = "available"
}

locals {
  name       = "maach-${var.environment}"
  account_id = data.aws_caller_identity.current.account_id
  region     = data.aws_region.current.region
  partition  = data.aws_partition.current.partition

  api_host   = "api.${var.domain_name}"
  web_host   = "app.${var.domain_name}"
  web_origin = "https://${local.web_host}"

  api_port     = 8080
  web_port     = 3000
  metrics_port = 9100

  # router.go, requestDeadline: the longest a request may take.
  request_deadline_seconds = 10
  # main.go, shutdownTimeout: how long the server waits for requests in
  # flight once it has stopped listening.
  shutdown_timeout_seconds = 15

  # uid and gid of "nonroot" in the distroless images both services are built on.
  nonroot = "65532:65532"

  db_name = "maach"
  db_port = 5432

  redis_port = 6379

  deployment_maximum_percent = 200
}

# The configured task counts and pool sizes against what the database
# allows. A budget that does not fit fails the plan, below.
module "connection_budget" {
  source = "../connection-budget"

  max_connections            = var.db_max_connections
  reserved_connections       = var.db_reserved_connections
  api_max_tasks              = var.api_max_count
  worker_tasks               = var.worker_count
  db_max_conns               = var.db_max_conns
  db_browse_conns            = var.db_browse_conns
  db_worker_conns            = var.db_worker_conns
  deployment_maximum_percent = local.deployment_maximum_percent
}

# Holds nothing but the check: `terraform plan` stops here, before anything
# is changed, if the tasks could ask Postgres for more connections than
# max_connections leaves them.
resource "terraform_data" "connection_budget" {
  input = module.connection_budget.summary

  lifecycle {
    precondition {
      condition     = length(module.connection_budget.problems) == 0
      error_message = join(" ", module.connection_budget.problems)
    }
  }
}
