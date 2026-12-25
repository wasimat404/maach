# The task definitions as ECS would be sent them, decoded, for the tests in
# tests/ to read. Nothing else uses these.

locals {
  test_api_containers    = jsondecode(aws_ecs_task_definition.api.container_definitions)
  test_worker_containers = jsondecode(aws_ecs_task_definition.worker.container_definitions)

  test_api              = one([for c in local.test_api_containers : c if c.name == "api"])
  test_api_collector    = one([for c in local.test_api_containers : c if c.name == "collector"])
  test_worker           = one([for c in local.test_worker_containers : c if c.name == "worker"])
  test_worker_collector = one([for c in local.test_worker_containers : c if c.name == "collector"])
  test_web              = one(jsondecode(aws_ecs_task_definition.web.container_definitions))
  test_migrate          = one(jsondecode(aws_ecs_task_definition.migrate.container_definitions))
  test_db_roles         = one(jsondecode(aws_ecs_task_definition.db_roles.container_definitions))

  test_our_containers = [local.test_api, local.test_worker, local.test_web, local.test_migrate, local.test_db_roles]
  # tflint-ignore: terraform_unused_declarations
  test_all_containers = concat(local.test_our_containers, [local.test_api_collector, local.test_worker_collector])
}
