# Relational vs NoSQL Data Layer Benchmark

A shopping-cart service written in **Go** that runs against two interchangeable persistence
backends — **MySQL (AWS RDS)** and **DynamoDB** — to compare relational and NoSQL data layers
on the same API surface. The whole stack is provisioned on AWS with **Terraform** and deployed
as a container on **ECS Fargate**, so MySQL and DynamoDB can be benchmarked under identical
conditions by flipping a single variable.

> Originally built as a distributed-systems course project (Northeastern CS6650, *Building
> Scalable Distributed Systems*). Shared as a portfolio reference.

## What it does

- Exposes Product and Cart REST endpoints from a single Go (Gin) service.
- Selects the backend at runtime via the `DB_BACKEND` env var (`mysql` | `dynamodb`) — the
  application code is backend-agnostic behind a small storage interface.
- **MySQL design:** normalized schema (`shopping_carts`, `cart_items`) with foreign keys +
  `ON DELETE CASCADE`, indexes, and a tuned connection pool.
- **DynamoDB design:** single-item-per-cart with an embedded items list and
  `ConsistentRead = true` for strongly-consistent reads.
- Python test harness that measures create / read / update latency and validates
  read-after-write consistency.

## Architecture

```
Client ──HTTP──> ECS Fargate (Go / Gin API)
                      │
          DB_BACKEND ─┤── "mysql"    ──> RDS MySQL  (normalized, connection-pooled)
                      └── "dynamodb" ──> DynamoDB    (single-item, strongly consistent)
```

## Results (sample run)

| Operation    | MySQL (RDS) | DynamoDB |
|--------------|-------------|----------|
| create_cart  | ~65 ms      | ~85 ms   |
| add_item     | ~32 ms      | —        |
| get_cart     | ~38 ms      | —        |

- DynamoDB read-after-write consistency test: **100% consistent** with `ConsistentRead=true`
  (0 ms staleness window).
- Full per-operation numbers are in [`tests/`](tests/) (`*_test_results.json`).

*(Latencies are from a single AWS Learner-Lab run on `db.t3.micro` / `PAY_PER_REQUEST`; treat
as relative, not absolute.)*

## Layout

```
src/         Go API server (main.go), go.mod, multi-stage Dockerfile
terraform/   VPC, security groups, ECR, ECS, IAM, RDS MySQL, DynamoDB, outputs
tests/       Python performance + consistency tests, sample result JSONs
docker-compose.yml   Local MySQL for development
switch_backend.sh    Helper to flip the ECS task between MySQL and DynamoDB
```

## Running it

**Prerequisites:** AWS credentials, Terraform, Docker, Go 1.21+, Python 3 (`pip install requests`).

```bash
# Local MySQL
docker compose up -d
cd src && go run main.go        # serves on :8080

# Deploy to AWS (supply a DB password at apply time — no default is committed)
cd terraform
terraform init
terraform apply -var="db_password=$(openssl rand -base64 18)"

# Benchmark (URL comes from `terraform output`)
cd ../tests
python3 test_performance.py http://<server-ip>:8080 mysql_test_results.json
python3 test_consistency.py  http://<server-ip>:8080
```

Switch the live backend without redeploying code:

```bash
./switch_backend.sh dynamodb   # or: mysql
```

## Tech stack

Go (Gin, `aws-sdk-go-v2`, `go-sql-driver/mysql`) · AWS RDS (MySQL) · DynamoDB · ECS Fargate ·
ECR · Terraform · Docker
