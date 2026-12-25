# Where the numbers go and who is told.
#
# The API and the worker say how they are in Prometheus metrics on port 9100.
# A collector in each task (ecs_tasks.tf) writes them to the managed
# Prometheus workspace here. The workspace evaluates the alert rules in
# deploy/observability/prometheus/rules.yml, the same file that is tested in
# CI and runs against a local Prometheus, and its alert manager sends what
# fires to one of two SNS topics.
#
# What the application cannot see about itself (the load balancer, the
# database's host, Redis's memory, whether the tasks are running at all) is
# watched by CloudWatch alarms instead (alarms.tf), which go to the same
# topics.

resource "aws_prometheus_workspace" "this" {
  alias = local.name
}

locals {
  rules_file    = coalesce(var.prometheus_rules_file, "${path.module}/../../../observability/prometheus/rules.yml")
  rules_present = fileexists(local.rules_file)
}

# The rules file belongs to deploy/observability. A checkout without it gets
# a workspace with no rules, and a warning at every plan that says so.
resource "aws_prometheus_rule_group_namespace" "maach" {
  count = local.rules_present ? 1 : 0

  name         = "maach"
  workspace_id = aws_prometheus_workspace.this.id
  data         = file(local.rules_file)
}

check "alert_rules_are_loaded" {
  assert {
    condition     = local.rules_present
    error_message = "No alert rules file at ${local.rules_file}: the Prometheus workspace would evaluate nothing and nobody would be told of anything the application reports."
  }
}

resource "aws_prometheus_alert_manager_definition" "this" {
  workspace_id = aws_prometheus_workspace.this.id

  definition = templatefile("${path.module}/templates/alertmanager.yaml.tftpl", {
    environment       = var.environment
    region            = local.region
    pages_topic_arn   = aws_sns_topic.alerts["pages"].arn
    tickets_topic_arn = aws_sns_topic.alerts["tickets"].arn
  })

  depends_on = [aws_sns_topic_policy.alerts]
}

# --- who is told -----------------------------------------------------------------

# "pages" wakes somebody. "tickets" is read in the morning.
resource "aws_sns_topic" "alerts" {
  for_each = toset(["pages", "tickets"])

  name = "${local.name}-${each.key}"
}

data "aws_iam_policy_document" "alerts_topic" {
  for_each = aws_sns_topic.alerts

  statement {
    sid       = "PrometheusAlertManagerPublishes"
    actions   = ["sns:Publish", "sns:GetTopicAttributes"]
    resources = [each.value.arn]

    principals {
      type        = "Service"
      identifiers = ["aps.amazonaws.com"]
    }

    condition {
      test     = "ArnEquals"
      variable = "aws:SourceArn"
      values   = [aws_prometheus_workspace.this.arn]
    }

    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }

  statement {
    sid       = "CloudWatchAlarmsPublish"
    actions   = ["sns:Publish"]
    resources = [each.value.arn]

    principals {
      type        = "Service"
      identifiers = ["cloudwatch.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
}

resource "aws_sns_topic_policy" "alerts" {
  for_each = aws_sns_topic.alerts

  arn    = each.value.arn
  policy = data.aws_iam_policy_document.alerts_topic[each.key].json
}

resource "aws_sns_topic_subscription" "pages" {
  for_each = toset(var.page_emails)

  topic_arn = aws_sns_topic.alerts["pages"].arn
  protocol  = "email"
  endpoint  = each.value
}

resource "aws_sns_topic_subscription" "tickets" {
  for_each = toset(var.ticket_emails)

  topic_arn = aws_sns_topic.alerts["tickets"].arn
  protocol  = "email"
  endpoint  = each.value
}
