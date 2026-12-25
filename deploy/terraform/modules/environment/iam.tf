# Two kinds of role per task.
#
# The execution role is ECS's own: it pulls the image, fetches the secrets
# the task definition names and writes the logs. The container cannot use it.
# Each kind of task has its own, allowed exactly its repository, its log
# groups and its secrets, so that the web app's cannot read the database
# password and the worker's cannot read the signing secret.
#
# The task role is what the process itself may do in AWS. The web app and the
# one-off tasks call nothing in AWS and have none.

data "aws_iam_policy_document" "assume_by_tasks" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }

    # Only this account's tasks, not anybody's who can name the role.
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account_id]
    }
  }
}

locals {
  execution = {
    api = {
      repository = "api"
      log_groups = ["api", "collector"]
      secrets    = values(local.api_secrets)
    }
    worker = {
      repository = "api"
      log_groups = ["worker", "collector"]
      secrets    = values(local.worker_secrets)
    }
    web = {
      repository = "web"
      log_groups = ["web"]
      secrets    = []
    }
    migrate = {
      repository = "api"
      log_groups = ["ops"]
      secrets    = [local.master_secret_arn]
    }
    db-roles = {
      repository = "api"
      log_groups = ["ops"]
      secrets = [
        local.master_secret_arn,
        aws_secretsmanager_secret.operator["db-app-password"].arn,
        aws_secretsmanager_secret.operator["db-browse-password"].arn,
      ]
    }
  }
}

resource "aws_iam_role" "execution" {
  for_each = local.execution

  name               = "${local.name}-${each.key}-execution"
  assume_role_policy = data.aws_iam_policy_document.assume_by_tasks.json
}

data "aws_iam_policy_document" "execution" {
  for_each = local.execution

  statement {
    sid       = "SignInToTheRegistry"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }

  statement {
    sid = "PullItsImage"
    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:GetDownloadUrlForLayer",
      "ecr:BatchGetImage",
    ]
    resources = [aws_ecr_repository.this[each.value.repository].arn]
  }

  statement {
    sid       = "WriteItsLogs"
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = [for name in each.value.log_groups : "${aws_cloudwatch_log_group.tasks[name].arn}:*"]
  }

  dynamic "statement" {
    for_each = length(each.value.secrets) > 0 ? [1] : []

    content {
      sid       = "FetchItsSecrets"
      actions   = ["secretsmanager:GetSecretValue"]
      resources = each.value.secrets
    }
  }
}

resource "aws_iam_role_policy" "execution" {
  for_each = local.execution

  name   = "execution"
  role   = aws_iam_role.execution[each.key].id
  policy = data.aws_iam_policy_document.execution[each.key].json
}

# --- what the API may do ---------------------------------------------------------

resource "aws_iam_role" "api_task" {
  name               = "${local.name}-api-task"
  assume_role_policy = data.aws_iam_policy_document.assume_by_tasks.json
}

# What internal/platform/storage calls, and nothing more:
#
#   PresignPut, Write, Copy (destination)       s3:PutObject
#   PresignGet, Head, Read, Copy (source)       s3:GetObject
#   Delete                                      s3:DeleteObject
#
# s3:ListBucket is not called but is what makes S3 answer "no such key" for a
# missing object; without it S3 answers "access denied", and the code's
# "not uploaded yet" (storage.ErrNotFound) would turn into a 500.
data "aws_iam_policy_document" "api_task" {
  statement {
    sid       = "DocumentsAndPhotographs"
    actions   = ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"]
    resources = ["${aws_s3_bucket.kyc.arn}/*", "${aws_s3_bucket.media.arn}/*"]
  }

  statement {
    sid       = "TellMissingFromForbidden"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.kyc.arn, aws_s3_bucket.media.arn]
  }

  statement {
    sid       = "CollectorWritesMetrics"
    actions   = ["aps:RemoteWrite"]
    resources = [aws_prometheus_workspace.this.arn]
  }
}

resource "aws_iam_role_policy" "api_task" {
  name   = "task"
  role   = aws_iam_role.api_task.id
  policy = data.aws_iam_policy_document.api_task.json
}

# --- what the worker may do ------------------------------------------------------

resource "aws_iam_role" "worker_task" {
  name               = "${local.name}-worker-task"
  assume_role_policy = data.aws_iam_policy_document.assume_by_tasks.json
}

# The worker is handed the photographs bucket (worker.go) and, as the code
# stands, never calls S3 with it: photographs are filed, linked and deleted
# by requests to the API (orders/review.go, orders/issue.go), not by any of
# the worker's duties. So it is given nothing in S3. The day a duty of the
# worker's touches a photograph, the grant goes here, on the media bucket
# alone; a shop's documents are none of its business.
data "aws_iam_policy_document" "worker_task" {
  statement {
    sid       = "CollectorWritesMetrics"
    actions   = ["aps:RemoteWrite"]
    resources = [aws_prometheus_workspace.this.arn]
  }
}

resource "aws_iam_role_policy" "worker_task" {
  name   = "task"
  role   = aws_iam_role.worker_task.id
  policy = data.aws_iam_policy_document.worker_task.json
}

# --- RDS's view of the database host -----------------------------------------------

data "aws_iam_policy_document" "assume_by_rds_monitoring" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["monitoring.rds.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "rds_monitoring" {
  count = var.db_enhanced_monitoring_interval > 0 ? 1 : 0

  name               = "${local.name}-rds-monitoring"
  assume_role_policy = data.aws_iam_policy_document.assume_by_rds_monitoring.json
}

resource "aws_iam_role_policy_attachment" "rds_monitoring" {
  count = var.db_enhanced_monitoring_interval > 0 ? 1 : 0

  role       = aws_iam_role.rds_monitoring[0].name
  policy_arn = "arn:${local.partition}:iam::aws:policy/service-role/AmazonRDSEnhancedMonitoringRole"
}
