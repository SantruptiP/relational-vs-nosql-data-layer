# ============================================================================
# ECR Repository
# ============================================================================

resource "aws_ecr_repository" "app" {
  name         = "hw8-shopping-cart-api"
  force_delete = true
}

# Get ECR authorization token
data "aws_ecr_authorization_token" "token" {}

provider "docker" {
  registry_auth {
    address  = data.aws_ecr_authorization_token.token.proxy_endpoint
    username = data.aws_ecr_authorization_token.token.user_name
    password = data.aws_ecr_authorization_token.token.password
  }
}

# Build Docker image
resource "docker_image" "app" {
  name = "${aws_ecr_repository.app.repository_url}:latest"
  build {
    context    = "../src"
    dockerfile = "Dockerfile"
  }

  triggers = {
    dir_sha1 = sha1(join("", [for f in fileset("../src", "**") : filesha1("../src/${f}")]))
  }
}

# Push to ECR
resource "docker_registry_image" "app" {
  name          = docker_image.app.name
  keep_remotely = false
}
