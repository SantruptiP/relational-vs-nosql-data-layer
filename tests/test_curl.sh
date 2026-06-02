#!/bin/bash
# Quick smoke test for shopping cart API (macOS + Linux compatible)
# Usage: ./test_curl.sh [SERVER_URL]

SERVER=${1:-"http://localhost:8080"}

echo "============================================"
echo "Testing Shopping Cart API at: $SERVER"
echo "============================================"

echo ""
echo "--- Health Check ---"
curl -s "$SERVER/health" | python3 -m json.tool 2>/dev/null || curl -s "$SERVER/health"

echo ""
echo ""
echo "--- 1. Create Shopping Cart (expect 201) ---"
BODY=$(curl -s -X POST "$SERVER/shopping-carts" \
  -H "Content-Type: application/json" \
  -d '{"customer_id": 1}')
echo "Body: $BODY"
CART_ID=$(echo "$BODY" | python3 -c "import sys,json; print(json.load(sys.stdin)['shopping_cart_id'])" 2>/dev/null)
echo "Cart ID: $CART_ID"

if [ -z "$CART_ID" ]; then
    echo "ERROR: Could not extract cart ID. Aborting."
    exit 1
fi

echo ""
echo "--- 2. Add Items to Cart $CART_ID (expect 204) ---"
curl -s -o /dev/null -w "Status: %{http_code}\n" -X POST "$SERVER/shopping-carts/$CART_ID/items" \
  -H "Content-Type: application/json" \
  -d '{"product_id": 42, "quantity": 2}'

echo ""
echo "--- 3. Add Another Item (expect 204) ---"
curl -s -o /dev/null -w "Status: %{http_code}\n" -X POST "$SERVER/shopping-carts/$CART_ID/items" \
  -H "Content-Type: application/json" \
  -d '{"product_id": 99, "quantity": 1}'

echo ""
echo "--- 4. Add Duplicate Product (quantity should increase) (expect 204) ---"
curl -s -o /dev/null -w "Status: %{http_code}\n" -X POST "$SERVER/shopping-carts/$CART_ID/items" \
  -H "Content-Type: application/json" \
  -d '{"product_id": 42, "quantity": 3}'

echo ""
echo "--- 5. Get Cart $CART_ID (expect 200 with items, product 42 qty=5) ---"
curl -s "$SERVER/shopping-carts/$CART_ID" | python3 -m json.tool 2>/dev/null || \
  curl -s "$SERVER/shopping-carts/$CART_ID"

echo ""
echo ""
echo "--- 6. Get Non-existent Cart (expect 404) ---"
curl -s -w "\nStatus: %{http_code}\n" "$SERVER/shopping-carts/99999"

echo ""
echo "--- 7. Create Cart with Invalid Data (expect 400) ---"
curl -s -w "\nStatus: %{http_code}\n" -X POST "$SERVER/shopping-carts" \
  -H "Content-Type: application/json" \
  -d '{"customer_id": -1}'

echo ""
echo "--- 8. Add Items to Non-existent Cart (expect 404) ---"
curl -s -w "\nStatus: %{http_code}\n" -X POST "$SERVER/shopping-carts/99999/items" \
  -H "Content-Type: application/json" \
  -d '{"product_id": 1, "quantity": 1}'

echo ""
echo "============================================"
echo "Smoke test complete!"
echo "============================================"
