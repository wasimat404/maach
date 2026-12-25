# One load balancer for both names: api.<domain> goes to the API, app.<domain>
# to the web app, anything else gets a 404.
#
# The API counts clients by address (rate limits, sign-in limits) and reads
# the address from X-Forwarded-For, trusting TRUSTED_PROXY_HOPS proxies. This
# load balancer appends the address it saw to that header and is the only
# proxy in front of the API, so the API is given TRUSTED_PROXY_HOPS=1
# (ecs_tasks.tf). Anything put in front of the load balancer later, a CDN for
# one, makes that 2.

locals {
  # A target is taken out of the load balancer before its task is told to
  # stop. Requests already on their way to it may take as long as the API
  # allows any request (10 s), so that is how long the target drains, plus
  # the SHUTDOWN_DELAY the process itself would wait. The default of 300 s
  # would make every release five minutes slower per batch and keep nothing
  # alive: order streams, the one thing that lives longer than a request,
  # are ended by the server itself when it stops (main.go, serve).
  deregistration_delay_seconds = local.request_deadline_seconds + var.shutdown_delay_seconds

  # Once told to stop, the API serves SHUTDOWN_DELAY more and then waits up
  # to 15 s for requests in flight. The task is killed after this long.
  api_stop_timeout_seconds = var.shutdown_delay_seconds + local.shutdown_timeout_seconds + 10
}

resource "aws_lb" "this" {
  name               = local.name
  load_balancer_type = "application"
  internal           = false
  security_groups    = [aws_security_group.alb.id]
  subnets            = aws_subnet.public[*].id

  # A request whose headers are not valid HTTP is dropped here, not passed on
  # for the API and the load balancer to disagree about.
  drop_invalid_header_fields = true
  desync_mitigation_mode     = "defensive"

  # The load balancer appends the client's address to X-Forwarded-For; the
  # API's TRUSTED_PROXY_HOPS=1 depends on exactly this mode.
  xff_header_processing_mode = "append"

  # An order stream sends a line every 15 s, so it never sits idle this long.
  idle_timeout = 60

  enable_deletion_protection = var.alb_deletion_protection

  access_logs {
    bucket  = aws_s3_bucket.alb_logs.id
    enabled = true
  }

  depends_on = [aws_s3_bucket_policy.alb_logs]
}

resource "aws_lb_target_group" "api" {
  name_prefix = "api-"
  vpc_id      = aws_vpc.this.id
  target_type = "ip"
  protocol    = "HTTP"
  port        = local.api_port

  deregistration_delay = local.deregistration_delay_seconds

  # /readyz answers 503 when Postgres is away and when the process has been
  # told to stop. It answers 200 without Redis ("degraded"): the API serves
  # without it.
  #
  # ECS replaces a task the load balancer calls unhealthy. With Postgres away
  # every task is unhealthy at once, and replacing them helps nothing: the
  # new ones cannot start without a database either, and the old ones were
  # still showing people the shops they had already looked at. So a task is
  # given 10 x 20 s of failing before it is called unhealthy, longer than a
  # Multi-AZ failover is expected to take. A task that has hung is caught
  # sooner by its own health check (/healthz, ecs_tasks.tf), and while every
  # target is unhealthy the load balancer sends to all of them anyway.
  health_check {
    path                = "/readyz"
    matcher             = "200"
    interval            = 20
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 10
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_lb_target_group" "web" {
  name_prefix = "web-"
  vpc_id      = aws_vpc.this.id
  target_type = "ip"
  protocol    = "HTTP"
  port        = local.web_port

  deregistration_delay = local.deregistration_delay_seconds

  health_check {
    path                = "/"
    matcher             = "200"
    interval            = 10
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_lb_listener" "http" {
  load_balancer_arn = aws_lb.this.arn
  protocol          = "HTTP"
  port              = 80

  default_action {
    type = "redirect"

    redirect {
      protocol    = "HTTPS"
      port        = "443"
      status_code = "HTTP_301"
    }
  }
}

resource "aws_lb_listener" "https" {
  load_balancer_arn = aws_lb.this.arn
  protocol          = "HTTPS"
  port              = 443
  certificate_arn   = var.certificate_arn

  # TLS 1.3, and 1.2 with forward-secret AEAD suites only. No TLS 1.0 or 1.1.
  ssl_policy = "ELBSecurityPolicy-TLS13-1-2-2021-06"

  # A request for a name that is neither of ours.
  default_action {
    type = "fixed-response"

    fixed_response {
      status_code  = "404"
      content_type = "text/plain"
      message_body = "not found"
    }
  }
}

resource "aws_lb_listener_rule" "api" {
  listener_arn = aws_lb_listener.https.arn
  priority     = 10

  condition {
    host_header {
      values = [local.api_host]
    }
  }

  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.api.arn
  }
}

resource "aws_lb_listener_rule" "web" {
  listener_arn = aws_lb_listener.https.arn
  priority     = 20

  condition {
    host_header {
      values = [local.web_host]
    }
  }

  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.web.arn
  }
}

# --- access logs -----------------------------------------------------------------

data "aws_elb_service_account" "this" {}

resource "aws_s3_bucket" "alb_logs" {
  bucket        = "${local.name}-alb-logs-${local.account_id}"
  force_destroy = var.force_destroy_buckets
}

resource "aws_s3_bucket_public_access_block" "alb_logs" {
  bucket = aws_s3_bucket.alb_logs.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# Load balancer logs can only be written to a bucket encrypted with S3's own
# keys.
resource "aws_s3_bucket_server_side_encryption_configuration" "alb_logs" {
  bucket = aws_s3_bucket.alb_logs.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "alb_logs" {
  bucket = aws_s3_bucket.alb_logs.id

  rule {
    id     = "expire"
    status = "Enabled"

    filter {}

    expiration {
      days = var.alb_access_log_retention_days
    }

    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

data "aws_iam_policy_document" "alb_logs" {
  statement {
    sid       = "LoadBalancerWritesItsLogs"
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.alb_logs.arn}/AWSLogs/${local.account_id}/*"]

    principals {
      type        = "AWS"
      identifiers = [data.aws_elb_service_account.this.arn]
    }
  }

  statement {
    sid       = "TLSOnly"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.alb_logs.arn, "${aws_s3_bucket.alb_logs.arn}/*"]

    principals {
      type        = "*"
      identifiers = ["*"]
    }

    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "alb_logs" {
  bucket = aws_s3_bucket.alb_logs.id
  policy = data.aws_iam_policy_document.alb_logs.json

  depends_on = [aws_s3_bucket_public_access_block.alb_logs]
}

# --- names -----------------------------------------------------------------------

resource "aws_route53_record" "api" {
  count = var.route53_zone_id == null ? 0 : 1

  zone_id = var.route53_zone_id
  name    = local.api_host
  type    = "A"

  alias {
    name                   = aws_lb.this.dns_name
    zone_id                = aws_lb.this.zone_id
    evaluate_target_health = true
  }
}

resource "aws_route53_record" "web" {
  count = var.route53_zone_id == null ? 0 : 1

  zone_id = var.route53_zone_id
  name    = local.web_host
  type    = "A"

  alias {
    name                   = aws_lb.this.dns_name
    zone_id                = aws_lb.this.zone_id
    evaluate_target_health = true
  }
}
