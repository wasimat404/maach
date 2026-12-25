# Redis 7 on ElastiCache: one primary and, where asked for, replicas in other
# zones with automatic failover.
#
# What lives here is not only a cache. Sign-in codes, rate-limit counters and
# the queue of push notifications are kept beside the cached pages, so the
# memory policy is noeviction: when memory is full a write is refused with an
# error, which is loud and is alarmed on well before (alarms.tf), instead of
# Redis quietly deleting somebody's sign-in code to make room. Giving the
# cache an instance of its own, which could then evict freely, is still open
# (audit finding A24).

resource "aws_elasticache_subnet_group" "this" {
  name       = local.name
  subnet_ids = aws_subnet.isolated[*].id
}

resource "aws_elasticache_parameter_group" "this" {
  name        = "${local.name}-redis7"
  family      = "redis7"
  description = "MAACH ${var.environment}"

  parameter {
    name  = "maxmemory-policy"
    value = "noeviction"
  }
}

resource "aws_elasticache_replication_group" "this" {
  replication_group_id = local.name
  description          = "MAACH ${var.environment}: sign-in codes, rate limits, push queue, cache"

  engine               = "redis"
  engine_version       = "7.1"
  node_type            = var.redis_node_type
  port                 = local.redis_port
  parameter_group_name = aws_elasticache_parameter_group.this.name

  num_cache_clusters         = 1 + var.redis_replicas
  automatic_failover_enabled = var.redis_replicas > 0
  multi_az_enabled           = var.redis_replicas > 0

  subnet_group_name  = aws_elasticache_subnet_group.this.name
  security_group_ids = [aws_security_group.redis.id]

  at_rest_encryption_enabled = true
  # The API only speaks rediss:// in production.
  transit_encryption_enabled = true
  transit_encryption_mode    = "required"

  # The token is read from the secret the operator filled and handed to
  # ElastiCache without being written to the state (secrets.tf).
  auth_token_wo         = ephemeral.aws_secretsmanager_secret_version.operator["redis-auth-token"].secret_string
  auth_token_wo_version = var.secrets_version
  # A changed token is accepted beside the old one, so that tasks still
  # holding the old one are not cut off before they are replaced.
  auth_token_update_strategy = "ROTATE"

  # Nothing in Redis needs restoring: codes and counters expire, the cache
  # is rebuilt, and notifications are in the database as well as the queue.
  snapshot_retention_limit = 0

  maintenance_window         = "sun:22:30-sun:23:30"
  auto_minor_version_upgrade = true
  apply_immediately          = true
}
