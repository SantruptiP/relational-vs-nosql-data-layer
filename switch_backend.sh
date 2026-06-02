#!/bin/bash
# Switch between MySQL and DynamoDB backends on AWS
# Usage: ./switch_backend.sh mysql|dynamodb

BACKEND=$1

if [ -z "$BACKEND" ]; then
    echo "Usage: ./switch_backend.sh mysql|dynamodb"
    exit 1
fi

if [ "$BACKEND" != "mysql" ] && [ "$BACKEND" != "dynamodb" ]; then
    echo "ERROR: Backend must be 'mysql' or 'dynamodb'"
    exit 1
fi

echo "Switching to $BACKEND backend..."
cd terraform

# Apply with the new backend
terraform apply -auto-approve -var="db_backend=$BACKEND"

echo ""
echo "Waiting 30 seconds for ECS to stabilize..."
sleep 30

echo ""
echo "New deployment with $BACKEND backend is running."
echo "Find the Fargate task public IP in the AWS ECS console."
echo ""
echo "Quick check:"
echo "  1. Go to AWS Console > ECS > Clusters > hw8-shopping-cart-cluster"
echo "  2. Click Tasks tab > click the running task"
echo "  3. Under 'Network', find the Public IP"
echo "  4. Test: curl http://<PUBLIC_IP>:8080/health"
