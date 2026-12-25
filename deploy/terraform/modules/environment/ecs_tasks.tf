# What runs: the API, the worker, the web app, and two tasks that are run by
# hand, once each per release or less (migrations, database roles).
#
# The same rules for every container of ours: not root, a root filesystem it
# cannot write to, every Linux capability dropped, no secret in the
# definition. A secret is named by its ARN and fetched by ECS when the task
# starts; its value is never in this file, in the plan or in the state.

locals {
  api_image = "${aws_ecr_repository.this["api"].repository_url}:${var.api_image_tag}"
  web_image = "${aws_ecr_repository.this["web"].repository_url}:${var.web_image_tag}"

  hardened = {
    user                   = local.nonroot
    readonlyRootFilesystem = true
    privileged             = false
    linuxParameters = {
      capabilities = { add = [], drop = ["ALL"] }
    }
  }

  log_configuration = {
    for name in local.log_groups : name => {
      logDriver = "awslogs"
      options = {
        "awslogs-group"         = aws_cloudwatch_log_group.tasks[name].name
        "awslogs-region"        = local.region
        "awslogs-stream-prefix" = name
      }
    }
  }

  # Read by both the API and the worker.
  common_environment = {
    MAACH_ENV    = "production"
    LOG_LEVEL    = "info"
    AWS_REGION   = local.region
    METRICS_ADDR = ":${local.metrics_port}"
  }

  push_environment = var.web_push_enabled ? { VAPID_SUBJECT = var.vapid_subject } : {}
  push_secrets     = var.web_push_enabled ? { VAPID_PRIVATE_KEY = aws_secretsmanager_secret.operator["vapid-private-key"].arn } : {}

  # The README's table of variables, as production needs them.
  api_environment = merge(local.common_environment, local.push_environment, {
    HTTP_ADDR                = ":${local.api_port}"
    WEB_ORIGIN               = local.web_origin
    TRUSTED_PROXY_HOPS       = "1"
    SHUTDOWN_DELAY           = "${var.shutdown_delay_seconds}s"
    SMS_PROVIDER             = "msg91"
    S3_KYC_BUCKET            = aws_s3_bucket.kyc.id
    S3_MEDIA_BUCKET          = aws_s3_bucket.media.id
    DB_MAX_CONNS             = tostring(var.db_max_conns)
    DB_BROWSE_CONNS          = tostring(var.db_browse_conns)
    OTP_MAX_SENDS_PER_MINUTE = tostring(var.otp_max_sends_per_minute)
  })

  api_secrets = merge(local.push_secrets, {
    DATABASE_URL          = aws_secretsmanager_secret.composed["database-url"].arn
    DATABASE_READ_URL     = aws_secretsmanager_secret.composed["database-read-url"].arn
    REDIS_URL             = aws_secretsmanager_secret.composed["redis-url"].arn
    AUTH_SECRET           = aws_secretsmanager_secret.operator["auth-secret"].arn
    MSG91_AUTH_KEY        = aws_secretsmanager_secret.operator["msg91-auth-key"].arn
    MSG91_OTP_TEMPLATE_ID = aws_secretsmanager_secret.operator["msg91-otp-template-id"].arn
  })

  worker_environment = merge(local.common_environment, local.push_environment, {
    S3_MEDIA_BUCKET = aws_s3_bucket.media.id
    DB_WORKER_CONNS = tostring(var.db_worker_conns)
  })

  worker_secrets = merge(local.push_secrets, {
    DATABASE_URL = aws_secretsmanager_secret.composed["database-url"].arn
    REDIS_URL    = aws_secretsmanager_secret.composed["redis-url"].arn
  })

  # Migrations and the role script connect straight to the primary as the
  # owner of the schema. The address carries no name or password: the driver
  # takes them from PGUSER and PGPASSWORD, which come from the secret RDS
  # keeps (and rotates) for the master user. A connection string with the
  # password written into it would go stale at the first rotation.
  ops_environment = {
    MAACH_ENV    = "production"
    LOG_LEVEL    = "info"
    DATABASE_URL = "postgres://${aws_db_instance.primary.address}:${local.db_port}/${local.db_name}?sslmode=require"
  }

  master_secret_arn = aws_db_instance.primary.master_user_secret[0].secret_arn

  ops_secrets = {
    PGUSER     = "${local.master_secret_arn}:username::"
    PGPASSWORD = "${local.master_secret_arn}:password::"
  }

  # `api db-roles apply` gives the two application roles these passwords.
  roles_secrets = merge(local.ops_secrets, {
    DB_APP_PASSWORD    = aws_secretsmanager_secret.operator["db-app-password"].arn
    DB_BROWSE_PASSWORD = aws_secretsmanager_secret.operator["db-browse-password"].arn
  })

  # The collector beside the API and beside the worker. It is not essential:
  # if it dies the task goes on serving and ECS starts the collector again.
  # Losing metrics for a minute must not cost a request.
  collector = {
    for job in ["api", "worker"] : job => {
      name      = "collector"
      image     = var.collector_image
      essential = false
      # No user is named: the collector's image already runs as its own
      # unprivileged one.
      readonlyRootFilesystem = true
      privileged             = false
      linuxParameters        = local.hardened.linuxParameters
      restartPolicy          = { enabled = true }
      environment = [{
        name = "AOT_CONFIG_CONTENT"
        value = templatefile("${path.module}/templates/collector.yaml.tftpl", {
          region           = local.region
          job              = "maach-${job}"
          metrics_port     = local.metrics_port
          remote_write_url = "${aws_prometheus_workspace.this.prometheus_endpoint}api/v1/remote_write"
        })
      }]
      healthCheck = {
        command     = ["CMD", "/healthcheck"]
        interval    = 30
        timeout     = 5
        retries     = 3
        startPeriod = 15
      }
      logConfiguration = local.log_configuration["collector"]
    }
  }

  runtime_platform = {
    operating_system_family = "LINUX"
    cpu_architecture        = var.cpu_architecture
  }
}

resource "aws_ecs_task_definition" "api" {
  family                   = "${local.name}-api"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = var.api_cpu
  memory                   = var.api_memory
  execution_role_arn       = aws_iam_role.execution["api"].arn
  task_role_arn            = aws_iam_role.api_task.arn

  runtime_platform {
    operating_system_family = local.runtime_platform.operating_system_family
    cpu_architecture        = local.runtime_platform.cpu_architecture
  }

  container_definitions = jsonencode([
    merge(local.hardened, {
      name      = "api"
      image     = local.api_image
      essential = true
      # Only the port customers are served on is given to the load balancer.
      # 9100 is listened on and published nowhere.
      portMappings = [{ containerPort = local.api_port, protocol = "tcp" }]
      environment  = [for name, value in local.api_environment : { name = name, value = value }]
      secrets      = [for name, arn in local.api_secrets : { name = name, valueFrom = arn }]
      stopTimeout  = local.api_stop_timeout_seconds
      # Liveness, not readiness: a task whose database is away is alive and
      # must not be killed for it. The image has no shell; the binary probes
      # itself.
      healthCheck = {
        command     = ["CMD", "/api", "probe", "http://127.0.0.1:${local.api_port}/healthz"]
        interval    = 10
        timeout     = 5
        retries     = 3
        startPeriod = 30
      }
      logConfiguration = local.log_configuration["api"]
    }),
    local.collector["api"],
  ])
}

resource "aws_ecs_task_definition" "worker" {
  family                   = "${local.name}-worker"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = var.worker_cpu
  memory                   = var.worker_memory
  execution_role_arn       = aws_iam_role.execution["worker"].arn
  task_role_arn            = aws_iam_role.worker_task.arn

  runtime_platform {
    operating_system_family = local.runtime_platform.operating_system_family
    cpu_architecture        = local.runtime_platform.cpu_architecture
  }

  container_definitions = jsonencode([
    merge(local.hardened, {
      name        = "worker"
      image       = local.api_image
      essential   = true
      command     = ["worker"]
      environment = [for name, value in local.worker_environment : { name = name, value = value }]
      secrets     = [for name, arn in local.worker_secrets : { name = name, valueFrom = arn }]
      stopTimeout = 30
      # The worker answers 200 on /healthz while it has finished a round of
      # its duties within five minutes.
      healthCheck = {
        command     = ["CMD", "/api", "probe", "http://127.0.0.1:${local.metrics_port}/healthz"]
        interval    = 30
        timeout     = 5
        retries     = 3
        startPeriod = 30
      }
      logConfiguration = local.log_configuration["worker"]
    }),
    local.collector["worker"],
  ])
}

resource "aws_ecs_task_definition" "web" {
  family                   = "${local.name}-web"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = var.web_cpu
  memory                   = var.web_memory
  execution_role_arn       = aws_iam_role.execution["web"].arn

  runtime_platform {
    operating_system_family = local.runtime_platform.operating_system_family
    cpu_architecture        = local.runtime_platform.cpu_architecture
  }

  # The one place the Next.js server writes: pictures it has resized. Losing
  # it costs resizing them again.
  volume {
    name = "next-cache"
  }

  container_definitions = jsonencode([
    merge(local.hardened, {
      name         = "web"
      image        = local.web_image
      essential    = true
      portMappings = [{ containerPort = local.web_port, protocol = "tcp" }]
      # NEXT_PUBLIC_* are compiled into the image; nothing is configured here.
      environment = []
      mountPoints = [{ sourceVolume = "next-cache", containerPath = "/app/apps/web/.next/cache", readOnly = false }]
      stopTimeout = 30
      # The image has no shell and no curl; Node asks itself.
      healthCheck = {
        command = [
          "CMD", "/nodejs/bin/node", "-e",
          "fetch('http://127.0.0.1:${local.web_port}/').then(r => process.exit(r.ok ? 0 : 1), () => process.exit(1))",
        ]
        interval    = 30
        timeout     = 10
        retries     = 3
        startPeriod = 60
      }
      logConfiguration = local.log_configuration["web"]
    }),
  ])
}

# Run by hand with `aws ecs run-task` (deploy/README.md), never as a service.

resource "aws_ecs_task_definition" "migrate" {
  family                   = "${local.name}-migrate"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.execution["migrate"].arn

  runtime_platform {
    operating_system_family = local.runtime_platform.operating_system_family
    cpu_architecture        = local.runtime_platform.cpu_architecture
  }

  container_definitions = jsonencode([
    merge(local.hardened, {
      name             = "api"
      image            = local.api_image
      essential        = true
      command          = ["migrate", "up"]
      environment      = [for name, value in local.ops_environment : { name = name, value = value }]
      secrets          = [for name, arn in local.ops_secrets : { name = name, valueFrom = arn }]
      logConfiguration = local.log_configuration["ops"]
    }),
  ])
}

resource "aws_ecs_task_definition" "db_roles" {
  family                   = "${local.name}-db-roles"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.execution["db-roles"].arn

  runtime_platform {
    operating_system_family = local.runtime_platform.operating_system_family
    cpu_architecture        = local.runtime_platform.cpu_architecture
  }

  container_definitions = jsonencode([
    merge(local.hardened, {
      name             = "api"
      image            = local.api_image
      essential        = true
      command          = ["db-roles", "apply"]
      environment      = [for name, value in local.ops_environment : { name = name, value = value }]
      secrets          = [for name, arn in local.roles_secrets : { name = name, valueFrom = arn }]
      logConfiguration = local.log_configuration["ops"]
    }),
  ])
}

# --- images ----------------------------------------------------------------------

# Each environment has its own repositories. A tag, once pushed, cannot be
# pushed again with different contents: what a task definition names is what
# was tested.
resource "aws_ecr_repository" "this" {
  for_each = toset(["api", "web"])

  name                 = "${local.name}-${each.key}"
  image_tag_mutability = "IMMUTABLE"
  force_delete         = var.force_destroy_buckets

  image_scanning_configuration {
    scan_on_push = true
  }
}

resource "aws_ecr_lifecycle_policy" "this" {
  for_each = aws_ecr_repository.this

  repository = each.value.name

  # Enough releases back to roll back to; the rest would only be paid for.
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep the last 50 images"
      selection = {
        tagStatus   = "any"
        countType   = "imageCountMoreThan"
        countNumber = 50
      }
      action = { type = "expire" }
    }]
  })
}
