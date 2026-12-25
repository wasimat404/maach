# What the commands in deploy/README.md need. None of these is a secret.

output "api_url" {
  description = "Where the API is served. NEXT_PUBLIC_API_URL of this environment's web image."
  value       = "https://${local.api_host}"
}

output "web_url" {
  description = "Where the web app is served."
  value       = local.web_origin
}

output "load_balancer_dns_name" {
  description = "What api.<domain> and app.<domain> must point at when route53_zone_id is not given."
  value       = aws_lb.this.dns_name
}

output "ecr_repository_urls" {
  description = "Where to push the API and the web image."
  value       = { for name, repository in aws_ecr_repository.this : name => repository.repository_url }
}

output "media_origin" {
  description = "NEXT_PUBLIC_MEDIA_ORIGIN of this environment's web image: where the API's signed URLs for photographs point."
  value       = "https://${aws_s3_bucket.media.bucket_regional_domain_name}"
}

output "documents_origin" {
  description = "NEXT_PUBLIC_DOCUMENTS_ORIGIN of this environment's web image: where the API's signed URLs for documents point."
  value       = "https://${aws_s3_bucket.kyc.bucket_regional_domain_name}"
}

output "cluster_name" {
  description = "The ECS cluster."
  value       = aws_ecs_cluster.this.name
}

output "service_names" {
  description = "The ECS services."
  value       = local.services
}

output "one_off_task_definitions" {
  description = "Task definition families to hand to `aws ecs run-task`."
  value = {
    migrate  = aws_ecs_task_definition.migrate.family
    db_roles = aws_ecs_task_definition.db_roles.family
  }
}

output "one_off_task_network" {
  description = "The --network-configuration of a one-off task."
  value = format(
    "awsvpcConfiguration={subnets=[%s],securityGroups=[%s],assignPublicIp=DISABLED}",
    join(",", aws_subnet.private[*].id), aws_security_group.ops.id,
  )
}

output "operator_secret_names" {
  description = "The secrets a person fills with `aws secretsmanager put-secret-value`."
  value       = { for name, secret in aws_secretsmanager_secret.operator : name => secret.name }
}

output "database_address" {
  description = "The primary's address."
  value       = aws_db_instance.primary.address
}

output "database_identifier" {
  description = "The primary's identifier, for restoring to a point in time."
  value       = aws_db_instance.primary.identifier
}

output "database_master_secret_arn" {
  description = "The secret RDS keeps the master user's password in."
  value       = local.master_secret_arn
}

output "redis_address" {
  description = "Redis's primary address."
  value       = aws_elasticache_replication_group.this.primary_endpoint_address
}

output "bucket_names" {
  description = "The two buckets."
  value       = { kyc = aws_s3_bucket.kyc.id, media = aws_s3_bucket.media.id }
}

output "prometheus_workspace_id" {
  description = "The managed Prometheus workspace."
  value       = aws_prometheus_workspace.this.id
}

output "prometheus_endpoint" {
  description = "The workspace's query address, for a Grafana data source (SigV4, service aps)."
  value       = aws_prometheus_workspace.this.prometheus_endpoint
}

output "alert_topic_arns" {
  description = "The SNS topics alerts are sent to."
  value       = { for name, topic in aws_sns_topic.alerts : name => topic.arn }
}

output "connection_budget" {
  description = "The database connection arithmetic the plan was checked against."
  value       = module.connection_budget.summary
}
