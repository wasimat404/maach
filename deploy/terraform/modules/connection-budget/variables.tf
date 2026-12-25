variable "max_connections" {
  description = "max_connections of the database server, as its parameter group sets it."
  type        = number
}

variable "reserved_connections" {
  description = "Connections kept back from the application: the server's own reserve for superusers, RDS's monitoring, a migration and a person with psql during an incident."
  type        = number
}

variable "api_max_tasks" {
  description = "The most API tasks autoscaling may run."
  type        = number
}

variable "worker_tasks" {
  description = "Worker tasks."
  type        = number
}

variable "db_max_conns" {
  description = "DB_MAX_CONNS of an API task."
  type        = number
}

variable "db_browse_conns" {
  description = "DB_BROWSE_CONNS of an API task. Counted against the primary even with a read replica: a replica that fails is replaced by pointing browsing at the primary."
  type        = number
}

variable "db_worker_conns" {
  description = "DB_WORKER_CONNS of a worker task."
  type        = number
}

variable "deployment_maximum_percent" {
  description = "The ECS services' deployment_maximum_percent: how far above the desired count a release may briefly go."
  type        = number
  default     = 200
}
