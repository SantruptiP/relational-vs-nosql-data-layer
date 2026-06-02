# ============================================================================
# DynamoDB Table for Shopping Carts
# ============================================================================

resource "aws_dynamodb_table" "shopping_carts" {
  name         = "hw8-shopping-carts"
  billing_mode = "PAY_PER_REQUEST" # On-demand - no capacity planning needed

  hash_key = "cart_id" # Partition key

  attribute {
    name = "cart_id"
    type = "S" # String
  }

  tags = {
    Name        = "hw8-shopping-carts"
    Environment = "dev"
  }
}
