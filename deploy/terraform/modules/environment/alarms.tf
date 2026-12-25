# CloudWatch alarms for what the application cannot see about itself. What it
# can see (errors by route, latency, its pools, the worker's rounds) is in
# the Prometheus rules; putting the same thing in two places would have them
# disagree.
#
# Every alarm tells the same topic when it recovers.

locals {
  pages   = [aws_sns_topic.alerts["pages"].arn]
  tickets = [aws_sns_topic.alerts["tickets"].arn]

  services = {
    api    = aws_ecs_service.api.name
    worker = aws_ecs_service.worker.name
    web    = aws_ecs_service.web.name
  }

  target_groups = {
    api = aws_lb_target_group.api.arn_suffix
    web = aws_lb_target_group.web.arn_suffix
  }

  databases = merge(
    { primary = aws_db_instance.primary.identifier },
    { for i, replica in aws_db_instance.replica : "replica" => replica.identifier },
  )

  redis_nodes = [for i in range(1 + var.redis_replicas) : format("%s-%03d", aws_elasticache_replication_group.this.replication_group_id, i + 1)]
}

# --- the load balancer -----------------------------------------------------------

# The load balancer itself answering 5xx: no healthy target, a target that
# closed the connection, or the load balancer in trouble. The application
# never saw these requests, so its own error-rate alert cannot.
resource "aws_cloudwatch_metric_alarm" "alb_5xx" {
  alarm_name        = "${local.name}-alb-5xx"
  alarm_description = "The load balancer is answering 5xx itself. Runbook: Postgres is down, slow or out of connections; Traffic surge."

  namespace   = "AWS/ApplicationELB"
  metric_name = "HTTPCode_ELB_5XX_Count"
  dimensions  = { LoadBalancer = aws_lb.this.arn_suffix }
  statistic   = "Sum"
  period      = 60

  comparison_operator = "GreaterThanThreshold"
  threshold           = 10
  evaluation_periods  = 3
  datapoints_to_alarm = 3
  treat_missing_data  = "notBreaching"

  alarm_actions = local.pages
  ok_actions    = local.pages
}

# More than 1% of what the targets answered was a 5xx, for five minutes. The
# Prometheus rule MaachErrorRatio says the same from inside and names the
# route; this one still works when no metrics are arriving.
resource "aws_cloudwatch_metric_alarm" "target_5xx_ratio" {
  for_each = local.target_groups

  alarm_name        = "${local.name}-${each.key}-5xx-ratio"
  alarm_description = "More than 1% of ${each.key} answers are 5xx. Runbook: Postgres is down, slow or out of connections; Deploying and rolling back."

  comparison_operator = "GreaterThanThreshold"
  threshold           = 1
  evaluation_periods  = 5
  datapoints_to_alarm = 5
  treat_missing_data  = "notBreaching"

  metric_query {
    id          = "ratio"
    expression  = "IF(requests > 0, 100 * errors / requests, 0)"
    label       = "5xx, percent"
    return_data = true
  }

  metric_query {
    id = "errors"

    metric {
      namespace   = "AWS/ApplicationELB"
      metric_name = "HTTPCode_Target_5XX_Count"
      dimensions  = { LoadBalancer = aws_lb.this.arn_suffix, TargetGroup = each.value }
      stat        = "Sum"
      period      = 60
    }
  }

  metric_query {
    id = "requests"

    metric {
      namespace   = "AWS/ApplicationELB"
      metric_name = "RequestCount"
      dimensions  = { LoadBalancer = aws_lb.this.arn_suffix, TargetGroup = each.value }
      stat        = "Sum"
      period      = 60
    }
  }

  alarm_actions = local.pages
  ok_actions    = local.pages
}

# The runbook's "/readyz failing on more than one process": a target the load
# balancer has stopped trusting. One for a few minutes is a release or a
# replaced task; this waits five.
resource "aws_cloudwatch_metric_alarm" "unhealthy_targets" {
  for_each = local.target_groups

  alarm_name        = "${local.name}-${each.key}-unhealthy-targets"
  alarm_description = "${each.key} has targets failing their health check. For the API that is /readyz: Postgres is away, or the process is. Runbook: Postgres is down, slow or out of connections."

  namespace   = "AWS/ApplicationELB"
  metric_name = "UnHealthyHostCount"
  dimensions  = { LoadBalancer = aws_lb.this.arn_suffix, TargetGroup = each.value }
  statistic   = "Maximum"
  period      = 60

  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  evaluation_periods  = 5
  datapoints_to_alarm = 5
  treat_missing_data  = "notBreaching"

  alarm_actions = local.pages
  ok_actions    = local.pages
}

# --- the tasks -------------------------------------------------------------------

# Fewer tasks running than the service wants, for five minutes: tasks that
# die as they start (a bad image, a missing secret, the database refusing
# connections) or capacity that cannot be had. A release that fails this way
# is rolled back by ECS; this says that it happened.
resource "aws_cloudwatch_metric_alarm" "tasks_missing" {
  for_each = local.services

  alarm_name        = "${local.name}-${each.key}-tasks-missing"
  alarm_description = "${each.key} is running fewer tasks than it wants. Look at the service's events and the stopped tasks' reasons. Runbook: Deploying and rolling back."

  comparison_operator = "GreaterThanThreshold"
  threshold           = 0
  evaluation_periods  = 5
  datapoints_to_alarm = 5
  # No data is what a service that wants no tasks reports.
  treat_missing_data = "notBreaching"

  metric_query {
    id          = "missing"
    expression  = "desired - running"
    label       = "tasks missing"
    return_data = true
  }

  metric_query {
    id = "desired"

    metric {
      namespace   = "ECS/ContainerInsights"
      metric_name = "DesiredTaskCount"
      dimensions  = { ClusterName = aws_ecs_cluster.this.name, ServiceName = each.value }
      stat        = "Average"
      period      = 60
    }
  }

  metric_query {
    id = "running"

    metric {
      namespace   = "ECS/ContainerInsights"
      metric_name = "RunningTaskCount"
      dimensions  = { ClusterName = aws_ecs_cluster.this.name, ServiceName = each.value }
      stat        = "Average"
      period      = 60
    }
  }

  alarm_actions = local.pages
  ok_actions    = local.pages
}

# --- the database ----------------------------------------------------------------

resource "aws_cloudwatch_metric_alarm" "db_cpu" {
  for_each = local.databases

  alarm_name        = "${local.name}-db-${each.key}-cpu"
  alarm_description = "The database (${each.key}) has been above 80% CPU for ten minutes. Adding API tasks makes this worse. Runbook: Traffic surge, step 4."

  namespace   = "AWS/RDS"
  metric_name = "CPUUtilization"
  dimensions  = { DBInstanceIdentifier = each.value }
  statistic   = "Average"
  period      = 60

  comparison_operator = "GreaterThanThreshold"
  threshold           = 80
  evaluation_periods  = 10
  datapoints_to_alarm = 10
  treat_missing_data  = "missing"

  alarm_actions = local.tickets
  ok_actions    = local.tickets
}

# The runbook's "disk above 70%". Storage grows by itself up to
# db_max_allocated_storage, so this firing means it could not grow or is
# filling faster than it grows.
resource "aws_cloudwatch_metric_alarm" "db_storage" {
  for_each = local.databases

  alarm_name        = "${local.name}-db-${each.key}-storage"
  alarm_description = "The database (${each.key}) has less than 30% of its starting storage free."

  namespace   = "AWS/RDS"
  metric_name = "FreeStorageSpace"
  dimensions  = { DBInstanceIdentifier = each.value }
  statistic   = "Minimum"
  period      = 300

  comparison_operator = "LessThanThreshold"
  threshold           = var.db_allocated_storage * 1024 * 1024 * 1024 * 0.3
  evaluation_periods  = 3
  datapoints_to_alarm = 3
  treat_missing_data  = "missing"

  alarm_actions = local.tickets
  ok_actions    = local.tickets
}

# The runbook's "Postgres connections above 80% of its limit". The limit is
# known because the parameter group sets it.
resource "aws_cloudwatch_metric_alarm" "db_connections" {
  for_each = local.databases

  alarm_name        = "${local.name}-db-${each.key}-connections"
  alarm_description = "The database (${each.key}) holds more than 80% of the ${var.db_max_connections} connections it allows. The next tasks to start may be refused. Runbook: Postgres is down, slow or out of connections, step 2."

  namespace   = "AWS/RDS"
  metric_name = "DatabaseConnections"
  dimensions  = { DBInstanceIdentifier = each.value }
  statistic   = "Maximum"
  period      = 60

  comparison_operator = "GreaterThanThreshold"
  threshold           = floor(var.db_max_connections * 0.8)
  evaluation_periods  = 5
  datapoints_to_alarm = 5
  treat_missing_data  = "missing"

  alarm_actions = local.pages
  ok_actions    = local.pages
}

# Browsing is reading a copy that is this far behind. Thirty seconds is as
# stale as a cached page is allowed to be anyway; past that, a shop's stock
# edit takes visibly long to show.
resource "aws_cloudwatch_metric_alarm" "db_replica_lag" {
  count = var.db_read_replica_count

  alarm_name        = "${local.name}-db-replica-lag"
  alarm_description = "The read replica is more than 30 s behind the primary. Browsing shows old stock. If it does not recover, point DATABASE_READ_URL at the primary."

  namespace   = "AWS/RDS"
  metric_name = "ReplicaLag"
  dimensions  = { DBInstanceIdentifier = aws_db_instance.replica[count.index].identifier }
  statistic   = "Maximum"
  period      = 60

  comparison_operator = "GreaterThanThreshold"
  threshold           = 30
  evaluation_periods  = 5
  datapoints_to_alarm = 5
  # A replica that reports nothing has stopped replicating.
  treat_missing_data = "breaching"

  alarm_actions = local.tickets
  ok_actions    = local.tickets
}

# --- Redis -----------------------------------------------------------------------

# With noeviction, full memory means refused writes: no new sign-in codes,
# no rate limits, no push. This fires with a quarter left.
resource "aws_cloudwatch_metric_alarm" "redis_memory" {
  for_each = toset(local.redis_nodes)

  alarm_name        = "${local.name}-redis-memory-${each.key}"
  alarm_description = "Redis node ${each.key} is using more than 75% of its memory. At 100% writes are refused. Runbook: Redis is down or slow."

  namespace   = "AWS/ElastiCache"
  metric_name = "DatabaseMemoryUsagePercentage"
  dimensions  = { CacheClusterId = each.key }
  statistic   = "Maximum"
  period      = 60

  comparison_operator = "GreaterThanThreshold"
  threshold           = 75
  evaluation_periods  = 5
  datapoints_to_alarm = 5
  treat_missing_data  = "missing"

  alarm_actions = local.pages
  ok_actions    = local.pages
}

# There should never be one: the policy is noeviction. An eviction means the
# policy was changed, and that sign-in codes may be among what went.
resource "aws_cloudwatch_metric_alarm" "redis_evictions" {
  for_each = toset(local.redis_nodes)

  alarm_name        = "${local.name}-redis-evictions-${each.key}"
  alarm_description = "Redis node ${each.key} evicted keys. The memory policy is meant to be noeviction; check the parameter group."

  namespace   = "AWS/ElastiCache"
  metric_name = "Evictions"
  dimensions  = { CacheClusterId = each.key }
  statistic   = "Sum"
  period      = 300

  comparison_operator = "GreaterThanThreshold"
  threshold           = 0
  evaluation_periods  = 1
  datapoints_to_alarm = 1
  treat_missing_data  = "notBreaching"

  alarm_actions = local.tickets
  ok_actions    = local.tickets
}

# Redis runs commands on one thread; this is that thread.
resource "aws_cloudwatch_metric_alarm" "redis_cpu" {
  for_each = toset(local.redis_nodes)

  alarm_name        = "${local.name}-redis-cpu-${each.key}"
  alarm_description = "Redis node ${each.key}'s engine thread has been above 80% for ten minutes. Runbook: Redis is down or slow."

  namespace   = "AWS/ElastiCache"
  metric_name = "EngineCPUUtilization"
  dimensions  = { CacheClusterId = each.key }
  statistic   = "Average"
  period      = 60

  comparison_operator = "GreaterThanThreshold"
  threshold           = 80
  evaluation_periods  = 10
  datapoints_to_alarm = 10
  treat_missing_data  = "missing"

  alarm_actions = local.tickets
  ok_actions    = local.tickets
}
