# Everything the module reports, as one object:
#
#   terraform output -json maach | jq -r .cluster_name
output "maach" {
  description = "Names and addresses the commands in deploy/README.md use."
  value       = module.maach
}
