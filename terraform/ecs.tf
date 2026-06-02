# ============================================================================
# ECS Cluster
# ============================================================================

resource "aws_ecs_cluster" "main" {
  name = "hw8-shopping-cart-cluster"
}

# ============================================================================
# ECS Task Definition
# ============================================================================

resource "aws_ecs_task_definition" "app" {
  family                   = "hw8-shopping-cart-task"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = data.aws_iam_role.lab_role.arn
  task_role_arn            = data.aws_iam_role.lab_role.arn

  container_definitions = jsonencode([{
    name      = "shopping-cart-api"
    image     = "${aws_ecr_repository.app.repository_url}:latest"
    essential = true
    portMappings = [{
      containerPort = 8080
      protocol      = "tcp"
    }]
    environment = [
      { name = "DB_BACKEND", value = var.db_backend },
      { name = "PORT", value = "8080" },
      # MySQL env vars
      { name = "DB_HOST", value = aws_db_instance.mysql.address },
      { name = "DB_USER", value = var.db_username },
      { name = "DB_PASS", value = var.db_password },
      { name = "DB_NAME", value = var.db_name },
      # DynamoDB env vars
      { name = "DYNAMO_TABLE", value = aws_dynamodb_table.shopping_carts.name },
      { name = "AWS_REGION", value = var.region },
    ]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        "awslogs-group"         = aws_cloudwatch_log_group.app.name
        "awslogs-region"        = var.region
        "awslogs-stream-prefix" = "ecs"
      }
    }
  }])
}

# ============================================================================
# ECS Service
# ============================================================================

resource "aws_ecs_service" "app" {
  name            = "hw8-shopping-cart-service"
  cluster         = aws_ecs_cluster.main.id
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 1
  launch_type     = "FARGATE"

  network_configuration {
    subnets          = [aws_subnet.public_a.id]
    security_groups  = [aws_security_group.ecs_tasks.id]
    assign_public_ip = true
  }

  # Force new deployment when task definition changes
  force_new_deployment = true

  depends_on = [
    aws_db_instance.mysql,
    aws_dynamodb_table.shopping_carts,
  ]
}
