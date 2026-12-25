# tflint --init && tflint --recursive
#
# The bundled Terraform rules, all of them, plus the AWS rules: instance
# classes and node types that do not exist, invalid enum values and the like,
# which `terraform validate` accepts and AWS would refuse at apply.

plugin "terraform" {
  enabled = true
  preset  = "all"
}

plugin "aws" {
  enabled = true
  version = "0.50.0"
  source  = "github.com/terraform-linters/tflint-ruleset-aws"
}
