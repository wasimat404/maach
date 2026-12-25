# PostgreSQL 16. PostGIS is an extension the first migrations create; RDS
# ships it and the master user may install it.

locals {
  db_identifier = local.name

  # A final snapshot's name has to be new each time.
  db_final_snapshot = "${local.name}-final"
}

resource "aws_db_subnet_group" "this" {
  name       = local.name
  subnet_ids = aws_subnet.isolated[*].id
}

resource "aws_db_parameter_group" "this" {
  name_prefix = "${local.name}-pg16-"
  family      = "postgres16"
  description = "MAACH ${var.environment}"

  # Refuse any connection that is not encrypted. The API refuses to start in
  # production without sslmode=require; this is the same rule from the other
  # side, for everything that is not the API.
  parameter {
    name  = "rds.force_ssl"
    value = "1"
  }

  # Set, not left to the default formula, so that the connection budget is
  # checked against a number that is known (variables.tf, db_max_connections).
  parameter {
    name         = "max_connections"
    value        = tostring(var.db_max_connections)
    apply_method = "pending-reboot"
  }

  # Slow statements, with how long they took.
  parameter {
    name  = "log_min_duration_statement"
    value = tostring(var.db_slow_statement_ms)
  }

  # A statement that waited more than a second for a lock says so.
  parameter {
    name  = "log_lock_waits"
    value = "1"
  }

  lifecycle {
    create_before_destroy = true
  }
}

# Created here so that the logs RDS exports have an end date.
resource "aws_cloudwatch_log_group" "postgres" {
  for_each = toset(["postgresql", "upgrade"])

  name              = "/aws/rds/instance/${local.db_identifier}/${each.key}"
  retention_in_days = var.log_retention_days
}

resource "aws_db_instance" "primary" {
  identifier = local.db_identifier

  engine         = "postgres"
  engine_version = "16"
  instance_class = var.db_instance_class

  db_name  = local.db_name
  port     = local.db_port
  username = "maach_owner"
  # RDS makes the master password, keeps it in Secrets Manager and rotates
  # it. Nobody types it and it is never in Terraform's state. Only the
  # one-off tasks read it (ecs_tasks.tf); the API signs in as roles of its
  # own that cannot change the schema.
  manage_master_user_password = true

  storage_type          = "gp3"
  allocated_storage     = var.db_allocated_storage
  max_allocated_storage = var.db_max_allocated_storage
  storage_encrypted     = true

  db_subnet_group_name   = aws_db_subnet_group.this.name
  vpc_security_group_ids = [aws_security_group.db.id]
  publicly_accessible    = false
  multi_az               = var.db_multi_az
  parameter_group_name   = aws_db_parameter_group.this.name

  # Automated backups are what point-in-time recovery restores from: any
  # second within the retention, up to about five minutes ago.
  backup_retention_period  = var.db_backup_retention_days
  backup_window            = "20:00-21:00" # 01:30 to 02:30 in Kolkata
  maintenance_window       = "sun:21:30-sun:22:30"
  copy_tags_to_snapshot    = true
  delete_automated_backups = !var.db_deletion_protection

  deletion_protection       = var.db_deletion_protection
  skip_final_snapshot       = !var.db_deletion_protection
  final_snapshot_identifier = var.db_deletion_protection ? local.db_final_snapshot : null

  auto_minor_version_upgrade = true

  performance_insights_enabled          = true
  performance_insights_retention_period = 7
  monitoring_interval                   = var.db_enhanced_monitoring_interval
  monitoring_role_arn                   = var.db_enhanced_monitoring_interval > 0 ? aws_iam_role.rds_monitoring[0].arn : null

  enabled_cloudwatch_logs_exports = ["postgresql", "upgrade"]

  depends_on = [aws_cloudwatch_log_group.postgres]
}

# Public browsing reads from here when there is one (DATABASE_READ_URL). It
# is a copy that lags the primary by a moment, which is why only browsing
# uses it; the alarm on its lag is in alarms.tf.
resource "aws_db_instance" "replica" {
  count = var.db_read_replica_count

  identifier          = "${local.db_identifier}-replica"
  replicate_source_db = aws_db_instance.primary.identifier
  instance_class      = coalesce(var.db_replica_instance_class, var.db_instance_class)

  storage_type          = "gp3"
  max_allocated_storage = var.db_max_allocated_storage
  storage_encrypted     = true

  vpc_security_group_ids = [aws_security_group.db.id]
  publicly_accessible    = false
  parameter_group_name   = aws_db_parameter_group.this.name

  auto_minor_version_upgrade = true
  maintenance_window         = "sun:22:30-sun:23:30"

  performance_insights_enabled          = true
  performance_insights_retention_period = 7
  monitoring_interval                   = var.db_enhanced_monitoring_interval
  monitoring_role_arn                   = var.db_enhanced_monitoring_interval > 0 ? aws_iam_role.rds_monitoring[0].arn : null

  # A replica is rebuilt from the primary, not restored.
  skip_final_snapshot = true
}

locals {
  db_read_address = var.db_read_replica_count > 0 ? aws_db_instance.replica[0].address : aws_db_instance.primary.address
}
