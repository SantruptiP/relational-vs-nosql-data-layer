# ============================================================================
# IAM Roles for ECS (using Learner Lab pre-existing LabRole)
# ============================================================================

# Learner Lab provides a LabRole that has the necessary permissions
data "aws_iam_role" "lab_role" {
  name = "LabRole"
}

# CloudWatch Logs
resource "aws_cloudwatch_log_group" "app" {
  name              = "/ecs/hw8-shopping-cart-api"
  retention_in_days = 7
}
