# Everything that differs between dev, staging and production is a variable
# here. The defaults are the cautious ones (what production wants); the dev
# root turns them down.

# --- identity ----------------------------------------------------------------

variable "environment" {
  description = "Name of the environment. Part of every resource name."
  type        = string

  validation {
    condition     = contains(["dev", "staging", "production"], var.environment)
    error_message = "environment must be dev, staging or production."
  }
}

variable "domain_name" {
  description = "The environment's domain. The API is served at api.<domain_name> and the web app at app.<domain_name>."
  type        = string
}

variable "certificate_arn" {
  description = "ACM certificate in this region that covers api.<domain_name> and app.<domain_name>."
  type        = string
}

variable "route53_zone_id" {
  description = "Hosted zone to create the api. and app. records in. Null when DNS is kept somewhere else; point both names at the load balancer by hand then."
  type        = string
  default     = null
}

# --- network -----------------------------------------------------------------

variable "vpc_cidr" {
  description = "The VPC's range, a /16. Different in each environment so that they could be peered one day."
  type        = string

  validation {
    condition     = can(cidrhost(var.vpc_cidr, 0)) && endswith(var.vpc_cidr, "/16")
    error_message = "vpc_cidr must be a /16, such as 10.30.0.0/16."
  }
}

variable "az_count" {
  description = "Availability zones the environment spans."
  type        = number
  default     = 2

  validation {
    condition     = contains([2, 3], var.az_count)
    error_message = "az_count must be 2 or 3."
  }
}

variable "single_nat_gateway" {
  description = "One NAT gateway for all zones instead of one each. Cheaper; the zone it lives in then takes every task's way out with it when it fails."
  type        = bool
  default     = false
}

variable "metrics_client_security_group_ids" {
  description = "Security groups allowed to reach port 9100 (metrics and the Go profiler) on API and worker tasks: a bastion or a VPN endpoint. Empty leaves the port reachable only from inside each task, which is all the collector needs."
  type        = list(string)
  default     = []
}

# --- images and releases -------------------------------------------------------

variable "api_image_tag" {
  description = "Tag of the API image in this environment's repository. Changing it is a release."
  type        = string
}

variable "web_image_tag" {
  description = "Tag of the web image in this environment's repository. The web image is built for one environment (its NEXT_PUBLIC_* addresses are compiled in)."
  type        = string
}

variable "collector_image" {
  description = "The AWS Distro for OpenTelemetry collector that runs beside the API and the worker and sends their metrics on."
  type        = string
  default     = "public.ecr.aws/aws-observability/aws-otel-collector:v0.52.0"
}

variable "cpu_architecture" {
  description = "What the images were built for: X86_64 or ARM64."
  type        = string
  default     = "X86_64"

  validation {
    condition     = contains(["X86_64", "ARM64"], var.cpu_architecture)
    error_message = "cpu_architecture must be X86_64 or ARM64."
  }
}

variable "services_running" {
  description = "False keeps every service at no tasks: for the first apply, before there are images and a schema, and for a dev environment nobody is using."
  type        = bool
  default     = true
}

variable "fargate_spot" {
  description = "Run tasks on Fargate Spot. Cheaper; tasks are taken away at two minutes' notice. Not for production."
  type        = bool
  default     = false
}

# --- the API -------------------------------------------------------------------

variable "api_cpu" {
  description = "CPU units of an API task (1024 is one vCPU), shared with its collector."
  type        = number
  default     = 2048
}

variable "api_memory" {
  description = "Memory of an API task in MiB."
  type        = number
  default     = 4096
}

variable "api_min_count" {
  description = "The fewest API tasks."
  type        = number
  default     = 2

  validation {
    condition     = var.api_min_count >= 1
    error_message = "api_min_count must be at least 1."
  }
}

variable "api_max_count" {
  description = "The most API tasks autoscaling may run. The database connection budget is checked at this number."
  type        = number
  default     = 4
}

variable "api_cpu_target" {
  description = "Average CPU, in percent, that autoscaling keeps the API's tasks at."
  type        = number
  default     = 60
}

variable "api_requests_per_target" {
  description = "Requests a minute per task that autoscaling keeps the API at. Measured on the test machine, a 2-vCPU process answers about 1,900 browsing requests a second (114,000 a minute) before it starts turning them away; the default is a third of that, because the measurement was of reads only and a new task takes a minute or two to arrive."
  type        = number
  default     = 36000
}

variable "otp_max_sends_per_minute" {
  description = "OTP_MAX_SENDS_PER_MINUTE: the most sign-in codes sent in a minute to all numbers together. It caps the SMS bill."
  type        = number
  default     = 300
}

variable "shutdown_delay_seconds" {
  description = "SHUTDOWN_DELAY: how long an API task goes on serving after it is told to stop."
  type        = number
  default     = 5
}

variable "web_push_enabled" {
  description = "Give the API and the worker the Web Push key (the vapid-private-key secret must then hold one) and VAPID_SUBJECT."
  type        = bool
  default     = true
}

variable "vapid_subject" {
  description = "VAPID_SUBJECT: whom a push service may contact about what is sent, a mailto: address or an https URL."
  type        = string
  default     = ""

  validation {
    condition     = var.vapid_subject == "" || startswith(var.vapid_subject, "mailto:") || startswith(var.vapid_subject, "https://")
    error_message = "vapid_subject must be a mailto: address or an https URL."
  }
}

# --- the worker ------------------------------------------------------------------

variable "worker_count" {
  description = "Worker tasks. The code lets several run at once; two means a dead one is not noticed by customers."
  type        = number
  default     = 2
}

variable "worker_cpu" {
  description = "CPU units of a worker task."
  type        = number
  default     = 512
}

variable "worker_memory" {
  description = "Memory of a worker task in MiB."
  type        = number
  default     = 1024
}

# --- the web app -----------------------------------------------------------------

variable "web_cpu" {
  description = "CPU units of a web task."
  type        = number
  default     = 1024
}

variable "web_memory" {
  description = "Memory of a web task in MiB."
  type        = number
  default     = 2048
}

variable "web_min_count" {
  description = "The fewest web tasks."
  type        = number
  default     = 2

  validation {
    condition     = var.web_min_count >= 1
    error_message = "web_min_count must be at least 1."
  }
}

variable "web_max_count" {
  description = "The most web tasks autoscaling may run."
  type        = number
  default     = 4
}

# --- the database ----------------------------------------------------------------

variable "db_instance_class" {
  description = "RDS instance class of the primary."
  type        = string
}

variable "db_max_connections" {
  description = "max_connections, set in the parameter group. RDS's own default is LEAST(DBInstanceClassMemory/9531392, 5000), where DBInstanceClassMemory is somewhat less than the class's nominal memory, so the default is not a number that can be read off a table. Setting it here makes the connection budget exact. Keep it below the nominal figure (memory in bytes / 9531392): 112 for 1 GiB, 225 for 2, 450 for 4, 901 for 8."
  type        = number
}

variable "db_reserved_connections" {
  description = "Connections of max_connections kept back from the application: Postgres's own reserve for superusers (3), RDS's monitoring, one migration, and a person with psql during an incident."
  type        = number
  default     = 10
}

variable "db_max_conns" {
  description = "DB_MAX_CONNS of an API task."
  type        = number
  default     = 14
}

variable "db_browse_conns" {
  description = "DB_BROWSE_CONNS of an API task."
  type        = number
  default     = 6
}

variable "db_worker_conns" {
  description = "DB_WORKER_CONNS of a worker task."
  type        = number
  default     = 10
}

variable "db_allocated_storage" {
  description = "Storage of the database in GiB to start with."
  type        = number
  default     = 50
}

variable "db_max_allocated_storage" {
  description = "Storage in GiB that RDS may grow the database to by itself."
  type        = number
  default     = 200
}

variable "db_multi_az" {
  description = "Keep a standby in another zone that takes over by itself."
  type        = bool
  default     = true
}

variable "db_backup_retention_days" {
  description = "Days of automated backups, which is also how far back point-in-time recovery reaches."
  type        = number
  default     = 14

  validation {
    condition     = var.db_backup_retention_days >= 1 && var.db_backup_retention_days <= 35
    error_message = "db_backup_retention_days must be 1 to 35. Zero would switch backups and point-in-time recovery off."
  }
}

variable "db_deletion_protection" {
  description = "Refuse to delete the database until this is switched off first."
  type        = bool
  default     = true
}

variable "db_read_replica_count" {
  description = "Read replicas. With one, public browsing (DATABASE_READ_URL) reads from it. The API takes one address, so more than one is not used."
  type        = number
  default     = 0

  validation {
    condition     = contains([0, 1], var.db_read_replica_count)
    error_message = "db_read_replica_count must be 0 or 1: DATABASE_READ_URL is one address."
  }
}

variable "db_replica_instance_class" {
  description = "Instance class of the read replica. Null means the primary's."
  type        = string
  default     = null
}

variable "db_slow_statement_ms" {
  description = "Statements slower than this many milliseconds are written to the Postgres log. The API cancels its own at 5000."
  type        = number
  default     = 500
}

variable "db_enhanced_monitoring_interval" {
  description = "Seconds between operating-system samples of the database host (RDS Enhanced Monitoring). 0 switches it off."
  type        = number
  default     = 60
}

# --- Redis -----------------------------------------------------------------------

variable "redis_node_type" {
  description = "ElastiCache node type."
  type        = string
}

variable "redis_replicas" {
  description = "Replicas of the Redis primary. With at least one, a replica in another zone takes over by itself."
  type        = number
  default     = 1
}

# --- secrets ---------------------------------------------------------------------

variable "secrets_version" {
  description = "Raise by one after putting a new value in redis-auth-token, db-app-password or db-browse-password. Terraform then reads them again, gives Redis the token and writes the three connection strings afresh. It never stores what it read."
  type        = number
  default     = 1
}

variable "secret_recovery_window_days" {
  description = "Days a deleted secret can still be restored. 0 deletes at once, which is what tearing down dev wants."
  type        = number
  default     = 30
}

# --- storage ---------------------------------------------------------------------

variable "force_destroy_buckets" {
  description = "Let `terraform destroy` delete buckets that still hold objects. For dev only: the KYC bucket holds shops' legal documents."
  type        = bool
  default     = false
}

variable "upload_expiry_days" {
  description = "Days after which an object under uploads/ is deleted. Uploads are copied to their kept key within minutes or never."
  type        = number
  default     = 1
}

variable "media_noncurrent_version_days" {
  description = "Days a deleted or overwritten photograph can still be brought back."
  type        = number
  default     = 30
}

# --- the load balancer and the firewall ---------------------------------------------

variable "alb_deletion_protection" {
  description = "Refuse to delete the load balancer until this is switched off first."
  type        = bool
  default     = true
}

variable "alb_access_log_retention_days" {
  description = "Days the load balancer's access logs are kept. They hold client addresses and full request paths."
  type        = number
  default     = 90
}

variable "waf_enabled" {
  description = "Put AWS WAF in front of the load balancer: the managed common rule set and a rate limit per client address."
  type        = bool
  default     = false
}

variable "waf_rate_limit" {
  description = "Requests from one address in five minutes before WAF blocks it. The API's own limit is 3,000 browsing requests a minute per address, set that high because a mobile carrier puts many phones behind one address; this must stay above it (15,000 in five minutes) so that the API's 429 with Retry-After is what an honest client meets first."
  type        = number
  default     = 20000

  validation {
    condition     = var.waf_rate_limit >= 15000
    error_message = "waf_rate_limit must be at least 15000, the API's own per-address limit over five minutes."
  }
}

variable "waf_common_rules_count_only" {
  description = "Have the managed common rule set count what it would block instead of blocking it. For the first days in front of real traffic."
  type        = bool
  default     = false
}

# --- logs, metrics and alerts ----------------------------------------------------------

variable "log_retention_days" {
  description = "Days CloudWatch keeps the tasks' and the database's logs."
  type        = number
  default     = 90
}

variable "page_emails" {
  description = "Addresses subscribed to the topic that pages. Each has to confirm by mail. Empty creates the topic with nobody on it; subscribe a paging service to it."
  type        = list(string)
  default     = []
}

variable "ticket_emails" {
  description = "Addresses subscribed to the topic for alerts that can wait for the morning."
  type        = list(string)
  default     = []
}

variable "prometheus_rules_file" {
  description = "The Prometheus alert rules loaded into the managed workspace."
  type        = string
  default     = null
}
