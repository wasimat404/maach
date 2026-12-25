variable "aws_account_id" {
  description = "The account this environment lives in. Terraform refuses to touch any other, whatever credentials it is run with."
  type        = string
}

variable "assume_role_arn" {
  description = "A role to assume before doing anything: how production is reached when it is in an account of its own. Null uses the caller's own identity."
  type        = string
  default     = null
}

variable "domain_name" {
  description = "The environment's domain: the API is api.<domain_name>, the web app app.<domain_name>."
  type        = string
}

variable "certificate_arn" {
  description = "ACM certificate in ap-south-1 covering api.<domain_name> and app.<domain_name>."
  type        = string
}

variable "route53_zone_id" {
  description = "Hosted zone to create the two names in. Null when DNS is kept elsewhere."
  type        = string
  default     = null
}

variable "api_image_tag" {
  description = "Tag of the API image to run. Changing it is a release."
  type        = string
}

variable "web_image_tag" {
  description = "Tag of the web image to run, built for this environment."
  type        = string
}

variable "services_running" {
  description = "False holds every service at no tasks: for the first apply, before there are images and a schema."
  type        = bool
  default     = true
}

variable "secrets_version" {
  description = "Raise by one after changing redis-auth-token, db-app-password or db-browse-password."
  type        = number
  default     = 1
}

variable "vapid_subject" {
  description = "VAPID_SUBJECT: a mailto: address or https URL a push service may contact."
  type        = string
}

variable "page_emails" {
  description = "Addresses that are mailed when an alert pages."
  type        = list(string)
  default     = []
}

variable "ticket_emails" {
  description = "Addresses that are mailed for alerts that can wait."
  type        = list(string)
  default     = []
}

variable "db_read_replica_count" {
  description = "1 adds a read replica and moves public browsing to it."
  type        = number
  default     = 0
}
