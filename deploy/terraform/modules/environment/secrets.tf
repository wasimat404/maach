# Secrets live in AWS Secrets Manager and reach a task through the "secrets"
# of its definition, by ARN. No secret value is in a task definition, in a
# variable or in Terraform's state.
#
# Two kinds:
#
# The first seven are filled by a person with the AWS CLI (deploy/README.md
# has the commands). Terraform creates them empty and never reads four of
# them.
#
# The last three are connection strings, which are a password wrapped in an
# address only Terraform knows (the database's, Redis's). Terraform reads the
# three passwords they need each time it runs, writes the strings, and keeps
# nothing: the reads are ephemeral and the writes are write-only arguments,
# neither of which is stored in the plan or the state. It writes again only
# when secrets_version is raised.

locals {
  operator_secrets = {
    "auth-secret"           = "AUTH_SECRET: keys access tokens and sign-in code hashes. 32 characters or more. Changing it signs everybody out."
    "redis-auth-token"      = "The Redis AUTH token. 16 to 128 letters and digits."
    "db-app-password"       = "Password of the maach_app database role, set by the db-roles task."
    "db-browse-password"    = "Password of the maach_browse database role, set by the db-roles task."
    "msg91-auth-key"        = "MSG91_AUTH_KEY: the SMS provider's key."
    "msg91-otp-template-id" = "MSG91_OTP_TEMPLATE_ID: the DLT-approved template for sign-in codes."
    "vapid-private-key"     = "VAPID_PRIVATE_KEY: this installation's Web Push key, from `api vapid-keys`. Replacing it ends every push subscription."
  }

  composed_secrets = {
    "database-url"      = "DATABASE_URL, written by Terraform from db-app-password and the database's address."
    "database-read-url" = "DATABASE_READ_URL, written by Terraform from db-browse-password and the replica's address (the primary's when there is no replica)."
    "redis-url"         = "REDIS_URL, written by Terraform from redis-auth-token and Redis's address."
  }

  # The driver does not verify the server's certificate at sslmode=require;
  # the connection is encrypted and the server is whoever answers at that
  # address inside the isolated subnets. verify-full needs the RDS
  # certificate bundle inside the API image, which it does not have.
  db_url_options = "sslmode=require"
}

resource "aws_secretsmanager_secret" "operator" {
  for_each = local.operator_secrets

  name                    = "maach/${var.environment}/${each.key}"
  description             = each.value
  recovery_window_in_days = var.secret_recovery_window_days
}

resource "aws_secretsmanager_secret" "composed" {
  for_each = local.composed_secrets

  name                    = "maach/${var.environment}/${each.key}"
  description             = each.value
  recovery_window_in_days = var.secret_recovery_window_days
}

# Read at plan and apply, used, and forgotten. If one of these has no value
# yet the plan fails and says which: fill it first.
ephemeral "aws_secretsmanager_secret_version" "operator" {
  for_each = toset(["redis-auth-token", "db-app-password", "db-browse-password"])

  secret_id = aws_secretsmanager_secret.operator[each.key].id
}

resource "aws_secretsmanager_secret_version" "database_url" {
  secret_id = aws_secretsmanager_secret.composed["database-url"].id

  secret_string_wo = format(
    "postgres://maach_app:%s@%s:%d/%s?%s",
    urlencode(ephemeral.aws_secretsmanager_secret_version.operator["db-app-password"].secret_string),
    aws_db_instance.primary.address, local.db_port, local.db_name, local.db_url_options,
  )
  secret_string_wo_version = var.secrets_version
}

# Browsing signs in as the role that cannot write, on the replica if there
# is one.
resource "aws_secretsmanager_secret_version" "database_read_url" {
  secret_id = aws_secretsmanager_secret.composed["database-read-url"].id

  secret_string_wo = format(
    "postgres://maach_browse:%s@%s:%d/%s?%s",
    urlencode(ephemeral.aws_secretsmanager_secret_version.operator["db-browse-password"].secret_string),
    local.db_read_address, local.db_port, local.db_name, local.db_url_options,
  )
  secret_string_wo_version = var.secrets_version
}

resource "aws_secretsmanager_secret_version" "redis_url" {
  secret_id = aws_secretsmanager_secret.composed["redis-url"].id

  secret_string_wo = format(
    "rediss://:%s@%s:%d/0",
    urlencode(ephemeral.aws_secretsmanager_secret_version.operator["redis-auth-token"].secret_string),
    aws_elasticache_replication_group.this.primary_endpoint_address, local.redis_port,
  )
  secret_string_wo_version = var.secrets_version
}
