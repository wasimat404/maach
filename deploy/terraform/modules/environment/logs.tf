# One log group per kind of task, each with an end date. The API writes one
# JSON line per request and never a phone number, an address or a coordinate.

locals {
  log_groups = toset(["api", "worker", "web", "ops", "collector"])
}

resource "aws_cloudwatch_log_group" "tasks" {
  for_each = local.log_groups

  name              = "/maach/${var.environment}/${each.key}"
  retention_in_days = var.log_retention_days
}
