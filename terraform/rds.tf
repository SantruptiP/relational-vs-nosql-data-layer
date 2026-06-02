# ============================================================================
# RDS MySQL Instance
# ============================================================================

resource "aws_db_subnet_group" "main" {
  name       = "hw8-db-subnet-group"
  subnet_ids = [aws_subnet.public_a.id, aws_subnet.public_b.id]

  tags = { Name = "hw8-db-subnet-group" }
}

resource "aws_db_instance" "mysql" {
  identifier     = "hw8-shopping-cart-db"
  engine         = "mysql"
  engine_version = "8.0"
  instance_class = "db.t3.micro"

  allocated_storage = 20
  storage_type      = "gp2"

  db_name  = var.db_name
  username = var.db_username
  password = var.db_password

  db_subnet_group_name   = aws_db_subnet_group.main.name
  vpc_security_group_ids = [aws_security_group.rds.id]

  # Assignment settings - NOT for production!
  skip_final_snapshot    = true
  deletion_protection    = false
  publicly_accessible    = false
  backup_retention_period = 0

  # Performance Insights (free tier)
  performance_insights_enabled = false

  tags = { Name = "hw8-mysql" }
}
