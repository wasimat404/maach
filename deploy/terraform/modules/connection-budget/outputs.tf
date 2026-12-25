output "problems" {
  description = "What is wrong with the budget, in words. Empty when it fits. The caller turns a non-empty list into a failed plan."
  value       = local.problems
}

output "peak" {
  description = "Connections the application opens at the configured maximum, in the middle of a release."
  value       = local.peak
}

output "usable" {
  description = "Connections the server can spare for the application."
  value       = local.usable
}

output "summary" {
  description = "The arithmetic in one line."
  value       = local.summary
}
