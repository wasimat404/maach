# The database connection budget, as arithmetic.
#
# Every API task opens DB_MAX_CONNS + DB_BROWSE_CONNS connections and every
# worker DB_WORKER_CONNS. Postgres refuses the connection after
# max_connections with "sorry, too many clients", and the process that asked
# fails to start. Scaling out is when that would be found out, which is the
# worst moment for it, so it is worked out here, and the environment module
# fails `terraform plan` when the configured maximum does not fit.
#
# This module has no provider and creates nothing, so that its tests
# (`terraform test`) run without an AWS account.

terraform {
  required_version = ">= 1.11"
}

locals {
  # During a rolling release old and new tasks run side by side, up to
  # deployment_maximum_percent of the desired count.
  surge = var.deployment_maximum_percent / 100

  api_per_task = var.db_max_conns + var.db_browse_conns
  api_peak     = ceil(var.api_max_tasks * local.surge) * local.api_per_task
  worker_peak  = ceil(var.worker_tasks * local.surge) * var.db_worker_conns

  peak   = local.api_peak + local.worker_peak
  usable = var.max_connections - var.reserved_connections

  # The API's own rule (internal/platform/db, WithinBudget): one process may
  # take at most half of what the server can spare, or it refuses to start.
  largest_process = max(local.api_per_task, var.db_worker_conns)

  summary = format(
    "%d API tasks x %d + %d workers x %d = %d connections at the peak of a release, of %d usable (max_connections %d, %d kept back)",
    ceil(var.api_max_tasks * local.surge), local.api_per_task,
    ceil(var.worker_tasks * local.surge), var.db_worker_conns,
    local.peak, local.usable, var.max_connections, var.reserved_connections,
  )

  problems = concat(
    local.peak <= local.usable ? [] : [
      "The database connection budget is exceeded: ${local.summary}. Lower the maximum task count or the pool sizes, choose a larger instance class with a higher max_connections, or put a pooler in front (DATABASE_POOLING=transaction).",
    ],
    local.largest_process * 2 <= local.usable ? [] : [
      "One process would open ${local.largest_process} connections, more than half of the ${local.usable} the server can spare. The API refuses to start like that (internal/platform/db, WithinBudget).",
    ],
  )
}
