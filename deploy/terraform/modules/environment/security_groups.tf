# Who may open a connection to whom. Every rule is here; a security group
# with no rule for something refuses it.
#
#   internet        -> load balancer   443, 80
#   load balancer   -> api             8080
#   load balancer   -> web             3000
#   api, worker     -> Postgres        5432
#   one-off tasks   -> Postgres        5432   (migrations, database roles)
#   api, worker     -> Redis           6379
#   named groups    -> api, worker     9100   (none unless asked for)
#   tasks           -> anywhere        443    (see "tasks_https" below)

resource "aws_security_group" "alb" {
  name_prefix = "${local.name}-alb-"
  description = "The load balancer"
  vpc_id      = aws_vpc.this.id

  tags = { Name = "${local.name}-alb" }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_security_group" "api" {
  name_prefix = "${local.name}-api-"
  description = "API tasks"
  vpc_id      = aws_vpc.this.id

  tags = { Name = "${local.name}-api" }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_security_group" "worker" {
  name_prefix = "${local.name}-worker-"
  description = "Worker tasks"
  vpc_id      = aws_vpc.this.id

  tags = { Name = "${local.name}-worker" }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_security_group" "web" {
  name_prefix = "${local.name}-web-"
  description = "Web tasks"
  vpc_id      = aws_vpc.this.id

  tags = { Name = "${local.name}-web" }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_security_group" "ops" {
  name_prefix = "${local.name}-ops-"
  description = "One-off tasks: migrations and database roles"
  vpc_id      = aws_vpc.this.id

  tags = { Name = "${local.name}-ops" }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_security_group" "db" {
  name_prefix = "${local.name}-db-"
  description = "Postgres"
  vpc_id      = aws_vpc.this.id

  tags = { Name = "${local.name}-db" }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_security_group" "redis" {
  name_prefix = "${local.name}-redis-"
  description = "Redis"
  vpc_id      = aws_vpc.this.id

  tags = { Name = "${local.name}-redis" }

  lifecycle {
    create_before_destroy = true
  }
}

# --- the load balancer ---------------------------------------------------------

resource "aws_vpc_security_group_ingress_rule" "alb_https" {
  security_group_id = aws_security_group.alb.id
  description       = "HTTPS from anywhere"
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
}

resource "aws_vpc_security_group_ingress_rule" "alb_http" {
  security_group_id = aws_security_group.alb.id
  description       = "HTTP from anywhere, answered with a redirect to HTTPS"
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 80
  to_port           = 80
}

resource "aws_vpc_security_group_egress_rule" "alb_to_api" {
  security_group_id            = aws_security_group.alb.id
  description                  = "To the API"
  referenced_security_group_id = aws_security_group.api.id
  ip_protocol                  = "tcp"
  from_port                    = local.api_port
  to_port                      = local.api_port
}

resource "aws_vpc_security_group_egress_rule" "alb_to_web" {
  security_group_id            = aws_security_group.alb.id
  description                  = "To the web app"
  referenced_security_group_id = aws_security_group.web.id
  ip_protocol                  = "tcp"
  from_port                    = local.web_port
  to_port                      = local.web_port
}

# --- into the tasks --------------------------------------------------------------

resource "aws_vpc_security_group_ingress_rule" "api_from_alb" {
  security_group_id            = aws_security_group.api.id
  description                  = "From the load balancer"
  referenced_security_group_id = aws_security_group.alb.id
  ip_protocol                  = "tcp"
  from_port                    = local.api_port
  to_port                      = local.api_port
}

resource "aws_vpc_security_group_ingress_rule" "web_from_alb" {
  security_group_id            = aws_security_group.web.id
  description                  = "From the load balancer"
  referenced_security_group_id = aws_security_group.alb.id
  ip_protocol                  = "tcp"
  from_port                    = local.web_port
  to_port                      = local.web_port
}

# Port 9100 serves the Go profiler as well as the metrics: a look inside the
# process. The load balancer has no rule for it and never will. The collector
# runs inside the task and needs no rule. These rules exist for an engineer
# who has to take a profile, coming from a group named on purpose.
resource "aws_vpc_security_group_ingress_rule" "api_metrics" {
  count = length(var.metrics_client_security_group_ids)

  security_group_id            = aws_security_group.api.id
  description                  = "Metrics and profiler, from a group named in metrics_client_security_group_ids"
  referenced_security_group_id = var.metrics_client_security_group_ids[count.index]
  ip_protocol                  = "tcp"
  from_port                    = local.metrics_port
  to_port                      = local.metrics_port
}

resource "aws_vpc_security_group_ingress_rule" "worker_metrics" {
  count = length(var.metrics_client_security_group_ids)

  security_group_id            = aws_security_group.worker.id
  description                  = "Metrics and profiler, from a group named in metrics_client_security_group_ids"
  referenced_security_group_id = var.metrics_client_security_group_ids[count.index]
  ip_protocol                  = "tcp"
  from_port                    = local.metrics_port
  to_port                      = local.metrics_port
}

# --- out of the tasks ------------------------------------------------------------

locals {
  # Every task pulls its image, fetches its secrets and writes its logs over
  # HTTPS to AWS. The API also calls the SMS provider, and the worker calls
  # the push service of whichever browser a customer uses, whose addresses
  # cannot be listed. So: HTTPS to anywhere, and nothing else to anywhere.
  task_groups = {
    api    = aws_security_group.api.id
    worker = aws_security_group.worker.id
    web    = aws_security_group.web.id
    ops    = aws_security_group.ops.id
  }

  # The web app holds no connection to the database or Redis.
  postgres_clients = {
    api    = aws_security_group.api.id
    worker = aws_security_group.worker.id
    ops    = aws_security_group.ops.id
  }

  redis_clients = {
    api    = aws_security_group.api.id
    worker = aws_security_group.worker.id
  }
}

resource "aws_vpc_security_group_egress_rule" "tasks_https" {
  for_each = local.task_groups

  security_group_id = each.value
  description       = "HTTPS to AWS APIs, the SMS provider and push services"
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
}

resource "aws_vpc_security_group_egress_rule" "to_postgres" {
  for_each = local.postgres_clients

  security_group_id            = each.value
  description                  = "To Postgres"
  referenced_security_group_id = aws_security_group.db.id
  ip_protocol                  = "tcp"
  from_port                    = local.db_port
  to_port                      = local.db_port
}

resource "aws_vpc_security_group_ingress_rule" "postgres" {
  for_each = local.postgres_clients

  security_group_id            = aws_security_group.db.id
  description                  = "From ${each.key} tasks"
  referenced_security_group_id = each.value
  ip_protocol                  = "tcp"
  from_port                    = local.db_port
  to_port                      = local.db_port
}

resource "aws_vpc_security_group_egress_rule" "to_redis" {
  for_each = local.redis_clients

  security_group_id            = each.value
  description                  = "To Redis"
  referenced_security_group_id = aws_security_group.redis.id
  ip_protocol                  = "tcp"
  from_port                    = local.redis_port
  to_port                      = local.redis_port
}

resource "aws_vpc_security_group_ingress_rule" "redis" {
  for_each = local.redis_clients

  security_group_id            = aws_security_group.redis.id
  description                  = "From ${each.key} tasks"
  referenced_security_group_id = each.value
  ip_protocol                  = "tcp"
  from_port                    = local.redis_port
  to_port                      = local.redis_port
}
