# ============================================================================
# Outputs
# ============================================================================

output "ecs_cluster_name" {
  value = aws_ecs_cluster.main.name
}

output "ecs_service_name" {
  value = aws_ecs_service.app.name
}

output "ecr_repository_url" {
  value = aws_ecr_repository.app.repository_url
}

output "rds_endpoint" {
  value = aws_db_instance.mysql.endpoint
}

output "rds_address" {
  value = aws_db_instance.mysql.address
}

output "dynamodb_table_name" {
  value = aws_dynamodb_table.shopping_carts.name
}

output "vpc_id" {
  value = aws_vpc.main.id
}
