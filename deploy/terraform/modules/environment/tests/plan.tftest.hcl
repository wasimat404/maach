# A plan of the whole environment against a made-up AWS: no account, no
# credentials, nothing created. It proves that every expression evaluates
# (addresses, loops, templates, the task definitions' JSON) for each
# environment's shape, which `terraform validate` alone does not.
#
#   terraform init -backend=false && terraform test
#
# It proves nothing about what AWS would say to any of it.

mock_provider "aws" {
  mock_data "aws_availability_zones" {
    defaults = {
      names = ["ap-south-1a", "ap-south-1b", "ap-south-1c"]
    }
  }

  mock_data "aws_caller_identity" {
    defaults = {
      account_id = "000000000000"
    }
  }

  mock_data "aws_region" {
    defaults = {
      region = "ap-south-1"
    }
  }

  mock_data "aws_partition" {
    defaults = {
      partition = "aws"
    }
  }

  mock_data "aws_elb_service_account" {
    defaults = {
      arn = "arn:aws:iam::718504428378:root"
    }
  }

  mock_data "aws_iam_policy_document" {
    defaults = {
      json = "{\"Version\":\"2012-10-17\",\"Statement\":[]}"
    }
  }

  # What an apply against the made-up AWS gives back where the provider
  # checks that a value looks like the real thing.
  mock_resource "aws_sns_topic" {
    defaults = {
      arn = "arn:aws:sns:ap-south-1:000000000000:mock"
    }
  }

  mock_resource "aws_iam_role" {
    defaults = {
      arn = "arn:aws:iam::000000000000:role/mock"
    }
  }

  mock_resource "aws_lb" {
    defaults = {
      arn        = "arn:aws:elasticloadbalancing:ap-south-1:000000000000:loadbalancer/app/mock/0000000000000000"
      arn_suffix = "app/mock/0000000000000000"
      dns_name   = "mock.ap-south-1.elb.amazonaws.com"
      zone_id    = "ZP97RAFLXTNZK"
    }
  }

  mock_resource "aws_lb_target_group" {
    defaults = {
      arn        = "arn:aws:elasticloadbalancing:ap-south-1:000000000000:targetgroup/mock/0000000000000000"
      arn_suffix = "targetgroup/mock/0000000000000000"
    }
  }

  mock_resource "aws_lb_listener" {
    defaults = {
      arn = "arn:aws:elasticloadbalancing:ap-south-1:000000000000:listener/app/mock/0000000000000000/0000000000000000"
    }
  }

  mock_resource "aws_secretsmanager_secret" {
    defaults = {
      arn = "arn:aws:secretsmanager:ap-south-1:000000000000:secret:mock-AbCdEf"
    }
  }

  mock_resource "aws_ecr_repository" {
    defaults = {
      arn            = "arn:aws:ecr:ap-south-1:000000000000:repository/mock"
      repository_url = "000000000000.dkr.ecr.ap-south-1.amazonaws.com/mock"
    }
  }

  mock_resource "aws_cloudwatch_log_group" {
    defaults = {
      arn = "arn:aws:logs:ap-south-1:000000000000:log-group:mock"
    }
  }

  mock_resource "aws_prometheus_workspace" {
    defaults = {
      arn                 = "arn:aws:aps:ap-south-1:000000000000:workspace/ws-mock"
      prometheus_endpoint = "https://aps-workspaces.ap-south-1.amazonaws.com/workspaces/ws-mock/"
    }
  }

  mock_resource "aws_wafv2_web_acl" {
    defaults = {
      arn = "arn:aws:wafv2:ap-south-1:000000000000:regional/webacl/mock/00000000-0000-0000-0000-000000000000"
    }
  }

  mock_resource "aws_ecs_task_definition" {
    defaults = {
      arn = "arn:aws:ecs:ap-south-1:000000000000:task-definition/mock:1"
    }
  }

  mock_resource "aws_ecs_cluster" {
    defaults = {
      arn = "arn:aws:ecs:ap-south-1:000000000000:cluster/mock"
    }
  }

  mock_resource "aws_s3_bucket" {
    defaults = {
      arn                         = "arn:aws:s3:::mock"
      bucket_regional_domain_name = "mock.s3.ap-south-1.amazonaws.com"
    }
  }

  mock_resource "aws_db_instance" {
    defaults = {
      address = "mock.abcdefghijkl.ap-south-1.rds.amazonaws.com"
      master_user_secret = [{
        secret_arn    = "arn:aws:secretsmanager:ap-south-1:000000000000:secret:rds!db-mock-AbCdEf"
        secret_status = "active"
        kms_key_id    = "arn:aws:kms:ap-south-1:000000000000:key/00000000-0000-0000-0000-000000000000"
      }]
    }
  }

  # Stands in for what a person would have put in the three secrets
  # Terraform reads. Long enough to pass for a Redis token, and nothing else.
  mock_ephemeral "aws_secretsmanager_secret_version" {
    defaults = {
      secret_string = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    }
  }

  mock_resource "aws_elasticache_replication_group" {
    defaults = {
      primary_endpoint_address = "master.mock.abcdef.aps1.cache.amazonaws.com"
    }
  }
}

variables {
  environment     = "production"
  domain_name     = "maach.example"
  certificate_arn = "arn:aws:acm:ap-south-1:000000000000:certificate/00000000-0000-0000-0000-000000000000"
  api_image_tag   = "abc1234"
  web_image_tag   = "abc1234"
  vapid_subject   = "mailto:ops@maach.example"

  vpc_cidr           = "10.30.0.0/16"
  az_count           = 3
  db_instance_class  = "db.m6g.large"
  db_max_connections = 800
  redis_node_type    = "cache.m7g.large"
  api_min_count      = 3
  api_max_count      = 12
  waf_enabled        = true

  prometheus_rules_file = "./tests/fixtures/rules.yml"
}

run "production_shape" {
  command = plan

  assert {
    condition     = length(aws_subnet.private) == 3 && length(aws_nat_gateway.this) == 3
    error_message = "production spans three zones with a NAT gateway in each"
  }

  assert {
    condition     = aws_subnet.public[0].cidr_block == "10.30.0.0/24" && aws_subnet.isolated[0].cidr_block == "10.30.8.0/24" && aws_subnet.private[2].cidr_block == "10.30.48.0/20"
    error_message = "the subnets are not where network.tf says they are"
  }

  assert {
    condition     = aws_lb_target_group.api.deregistration_delay == "15"
    error_message = "a target drains for the request deadline plus SHUTDOWN_DELAY"
  }

  assert {
    condition     = aws_appautoscaling_target.api.min_capacity == 3 && aws_appautoscaling_target.api.max_capacity == 12
    error_message = "the API scales between its minimum and maximum"
  }

  assert {
    condition     = length(aws_wafv2_web_acl.this) == 1
    error_message = "the firewall is on"
  }

  assert {
    condition     = output.connection_budget == "24 API tasks x 20 + 4 workers x 10 = 520 connections at the peak of a release, of 790 usable (max_connections 800, 10 kept back)"
    error_message = "the connection budget is not the one written in envs/production/main.tf"
  }
}

# Applied, against the made-up AWS, so that the task definitions are whole
# and can be read back as the JSON that ECS would be sent.
run "task_definitions" {
  command = apply

  # Everything the README's table marks as a secret reaches the API by ARN,
  # through "secrets", and never as a plain environment variable.
  assert {
    condition = alltrue([
      for name in ["DATABASE_URL", "DATABASE_READ_URL", "REDIS_URL", "AUTH_SECRET", "MSG91_AUTH_KEY", "MSG91_OTP_TEMPLATE_ID", "VAPID_PRIVATE_KEY"] :
      contains(local.test_api.secrets[*].name, name) && !contains(local.test_api.environment[*].name, name)
    ])
    error_message = "a secret of the API is missing or is set as a plain environment variable"
  }

  assert {
    condition = alltrue([
      for name, value in {
        MAACH_ENV          = "production"
        HTTP_ADDR          = ":8080"
        METRICS_ADDR       = ":9100"
        TRUSTED_PROXY_HOPS = "1"
        SHUTDOWN_DELAY     = "5s"
        WEB_ORIGIN         = "https://app.maach.example"
        SMS_PROVIDER       = "msg91"
        DB_MAX_CONNS       = "14"
        DB_BROWSE_CONNS    = "6"
        AWS_REGION         = "ap-south-1"
        VAPID_SUBJECT      = "mailto:ops@maach.example"
      } : contains(local.test_api.environment, { name = name, value = value })
    ])
    error_message = "the API's settings are not what the README's table requires in production"
  }

  # Not root, a read-only root filesystem, no capabilities: every container.
  assert {
    condition = alltrue([
      for c in local.test_all_containers :
      c.readonlyRootFilesystem == true && c.privileged == false && c.linuxParameters.capabilities.drop == ["ALL"] && length(c.linuxParameters.capabilities.add) == 0
    ])
    error_message = "a container may write to its root filesystem or keeps a Linux capability"
  }

  assert {
    condition     = alltrue([for c in local.test_our_containers : c.user == "65532:65532"])
    error_message = "a container of ours does not run as the image's unprivileged user"
  }

  assert {
    condition     = local.test_api.healthCheck.command == ["CMD", "/api", "probe", "http://127.0.0.1:8080/healthz"] && local.test_worker.healthCheck.command == ["CMD", "/api", "probe", "http://127.0.0.1:9100/healthz"]
    error_message = "the health checks are not the image's own probe of /healthz"
  }

  # Only the customers' port is published; 9100 is not.
  assert {
    condition     = local.test_api.portMappings[*].containerPort == [8080] && !can(local.test_worker.portMappings[0])
    error_message = "a port other than 8080 is published by the API, or the worker publishes one"
  }

  assert {
    condition     = local.test_worker.command == ["worker"] && local.test_migrate.command == ["migrate", "up"] && local.test_db_roles.command == ["db-roles", "apply"]
    error_message = "a task runs the wrong command"
  }

  # The one-off tasks' address carries no user or password; those come from
  # the secret RDS keeps for the master user.
  assert {
    condition     = alltrue([for e in local.test_migrate.environment : !strcontains(e.value, "@") if e.name == "DATABASE_URL"]) && sort(local.test_migrate.secrets[*].name) == tolist(["PGPASSWORD", "PGUSER"])
    error_message = "the migration task's database address carries credentials, or it is not given the master user's"
  }

  assert {
    condition     = sort(local.test_db_roles.secrets[*].name) == tolist(["DB_APP_PASSWORD", "DB_BROWSE_PASSWORD", "PGPASSWORD", "PGUSER"])
    error_message = "the role task is not given the two passwords it sets"
  }

  # The collector is beside the API and the worker, and its death is not theirs.
  assert {
    condition     = local.test_api_collector.essential == false && local.test_worker_collector.essential == false && strcontains(local.test_worker_collector.environment[0].value, "job_name: maach-worker")
    error_message = "the collector is missing, is essential, or scrapes under the wrong job name"
  }

  assert {
    condition     = local.test_web.mountPoints[0].containerPath == "/app/apps/web/.next/cache" && length(local.test_web.environment) == 0
    error_message = "the web app has no writable place for its picture cache"
  }
}

run "dev_shape" {
  command = plan

  variables {
    environment        = "dev"
    vpc_cidr           = "10.10.0.0/16"
    az_count           = 2
    single_nat_gateway = true
    api_min_count      = 1
    api_max_count      = 2
    worker_count       = 1
    web_min_count      = 1
    web_max_count      = 2
    db_instance_class  = "db.t4g.micro"
    db_max_connections = 80
    db_max_conns       = 6
    db_browse_conns    = 3
    db_worker_conns    = 4
    db_multi_az        = false
    redis_node_type    = "cache.t4g.micro"
    redis_replicas     = 0
    waf_enabled        = false

    db_enhanced_monitoring_interval = 0
  }

  assert {
    condition     = length(aws_nat_gateway.this) == 1 && length(aws_subnet.private) == 2
    error_message = "dev has two zones and one NAT gateway"
  }

  assert {
    condition     = length(aws_wafv2_web_acl.this) == 0 && length(aws_iam_role.rds_monitoring) == 0
    error_message = "dev has no firewall and no enhanced monitoring"
  }

  assert {
    condition     = aws_elasticache_replication_group.this.num_cache_clusters == 1 && aws_elasticache_replication_group.this.automatic_failover_enabled == false
    error_message = "dev has one Redis node"
  }
}

# The services exist by now (the run above applied them), which is the case
# that matters: Terraform leaves a running service's count to autoscaling, so
# what it can do is take the worker to nothing and close autoscaling's range.
run "services_held_at_nothing" {
  command = plan

  variables {
    services_running = false
  }

  assert {
    condition     = aws_ecs_service.worker.desired_count == 0
    error_message = "services_running = false must stop the worker"
  }

  assert {
    condition     = aws_appautoscaling_target.api.min_capacity == 0 && aws_appautoscaling_target.api.max_capacity == 0 && aws_appautoscaling_target.web.max_capacity == 0
    error_message = "autoscaling must not keep or start tasks while services_running is false"
  }
}

run "too_many_api_tasks_for_the_database" {
  command = plan

  variables {
    api_max_count = 19
  }

  # 38 x 20 + 4 x 10 = 800 of 790.
  expect_failures = [terraform_data.connection_budget]
}

run "a_read_replica_gets_its_alarm" {
  command = plan

  variables {
    db_read_replica_count = 1
  }

  assert {
    condition     = length(aws_db_instance.replica) == 1 && length(aws_cloudwatch_metric_alarm.db_replica_lag) == 1
    error_message = "a replica comes with an alarm on its lag"
  }

  assert {
    condition     = contains(keys(aws_cloudwatch_metric_alarm.db_cpu), "replica")
    error_message = "the replica is watched like the primary"
  }
}

run "a_checkout_without_the_rules_file_says_so" {
  command = plan

  variables {
    prometheus_rules_file = "./tests/fixtures/no-such-file.yml"
  }

  expect_failures = [check.alert_rules_are_loaded]
}
