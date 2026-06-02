variable "region" {
  default = "us-east-1"
}

variable "db_username" {
  default = "admin"
}

# No default on purpose — supply at apply time, e.g.:
#   terraform apply -var="db_password=$(openssl rand -base64 18)"
# or via a git-ignored terraform.tfvars / TF_VAR_db_password env var.
variable "db_password" {
  type      = string
  sensitive = true
}

variable "db_name" {
  default = "ecommerce"
}

# Set to "mysql" or "dynamodb" to control which backend the ECS task uses
variable "db_backend" {
  default = "mysql"
}
