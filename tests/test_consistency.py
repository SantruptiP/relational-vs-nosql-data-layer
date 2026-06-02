#!/usr/bin/env python3
"""
HW8 DynamoDB Eventual Consistency Test
Tests read-after-write consistency behavior.

Usage:
    python3 test_consistency.py <SERVER_URL>
"""

import requests
import json
import time
import sys


def test_read_after_write(base_url, num_tests=20):
    """Create a cart and immediately read it back. Check for consistency delays."""
    print("=" * 60)
    print("Test 1: Read-After-Write Consistency")
    print("  Creating cart, then immediately reading it back")
    print("=" * 60)

    inconsistencies = 0
    results = []

    for i in range(num_tests):
        # Create cart
        r_create = requests.post(f"{base_url}/shopping-carts", json={"customer_id": 9000 + i})
        if r_create.status_code not in [200, 201]:
            print(f"  Test {i+1}: Create failed ({r_create.status_code})")
            continue

        cart_id = r_create.json().get("shopping_cart_id")

        # Immediately read it back (no delay)
        r_get = requests.get(f"{base_url}/shopping-carts/{cart_id}")

        if r_get.status_code == 200:
            results.append({"test": i + 1, "consistent": True, "delay_ms": 0})
        else:
            inconsistencies += 1
            results.append({"test": i + 1, "consistent": False, "status": r_get.status_code})
            print(f"  Test {i+1}: INCONSISTENCY! Cart {cart_id} not found immediately after create")

            # Retry after delay to see when it becomes consistent
            for delay in [10, 50, 100, 500]:
                time.sleep(delay / 1000.0)
                r_retry = requests.get(f"{base_url}/shopping-carts/{cart_id}")
                if r_retry.status_code == 200:
                    results[-1]["became_consistent_after_ms"] = delay
                    print(f"    -> Became consistent after {delay}ms")
                    break

    print(f"\n  Results: {num_tests - inconsistencies}/{num_tests} immediately consistent")
    print(f"  Inconsistencies observed: {inconsistencies}")
    return results


def test_write_then_read_items(base_url, num_tests=20):
    """Add item to cart, then immediately read cart to check if item is present."""
    print("\n" + "=" * 60)
    print("Test 2: Add Item Then Immediate Read")
    print("  Adding item, then immediately fetching cart")
    print("=" * 60)

    inconsistencies = 0
    results = []

    # Pre-create carts
    cart_ids = []
    for i in range(num_tests):
        r = requests.post(f"{base_url}/shopping-carts", json={"customer_id": 8000 + i})
        if r.status_code in [200, 201]:
            cart_ids.append(r.json()["shopping_cart_id"])
    time.sleep(1)  # Let creates settle

    for i, cart_id in enumerate(cart_ids):
        product_id = 5000 + i

        # Add item
        r_add = requests.post(
            f"{base_url}/shopping-carts/{cart_id}/items",
            json={"product_id": product_id, "quantity": 1}
        )
        if r_add.status_code not in [200, 204]:
            print(f"  Test {i+1}: Add item failed ({r_add.status_code})")
            continue

        # Immediately read cart
        r_get = requests.get(f"{base_url}/shopping-carts/{cart_id}")
        if r_get.status_code == 200:
            cart = r_get.json()
            items = cart.get("items", [])
            found = any(item.get("product_id") == product_id for item in items)
            if found:
                results.append({"test": i + 1, "consistent": True})
            else:
                inconsistencies += 1
                results.append({"test": i + 1, "consistent": False, "reason": "item_not_found"})
                print(f"  Test {i+1}: INCONSISTENCY! Item {product_id} not in cart {cart_id} right after add")
        else:
            inconsistencies += 1
            results.append({"test": i + 1, "consistent": False, "reason": "cart_not_found"})

    print(f"\n  Results: {len(cart_ids) - inconsistencies}/{len(cart_ids)} immediately consistent")
    print(f"  Inconsistencies observed: {inconsistencies}")
    return results


def test_rapid_updates(base_url, num_updates=10):
    """Rapidly update the same cart and check final state."""
    print("\n" + "=" * 60)
    print("Test 3: Rapid Updates to Same Cart")
    print(f"  Adding {num_updates} items rapidly, then checking final state")
    print("=" * 60)

    # Create a cart
    r = requests.post(f"{base_url}/shopping-carts", json={"customer_id": 7777})
    if r.status_code not in [200, 201]:
        print("  Failed to create cart")
        return []
    cart_id = r.json()["shopping_cart_id"]

    # Rapidly add different items
    for i in range(num_updates):
        requests.post(
            f"{base_url}/shopping-carts/{cart_id}/items",
            json={"product_id": 6000 + i, "quantity": 1}
        )

    # Small pause then check
    time.sleep(0.5)
    r_get = requests.get(f"{base_url}/shopping-carts/{cart_id}")
    if r_get.status_code == 200:
        cart = r_get.json()
        items = cart.get("items", [])
        print(f"  Expected {num_updates} items, found {len(items)} items")
        if len(items) == num_updates:
            print("  All items present - fully consistent!")
        else:
            print(f"  WARNING: Missing {num_updates - len(items)} items")
            missing = set(range(6000, 6000 + num_updates)) - set(i["product_id"] for i in items)
            print(f"  Missing product_ids: {missing}")
    else:
        print(f"  Failed to get cart: {r_get.status_code}")

    return [{"expected_items": num_updates, "actual_items": len(items) if r_get.status_code == 200 else 0}]


def main():
    if len(sys.argv) != 2:
        print("Usage: python3 test_consistency.py <SERVER_URL>")
        sys.exit(1)

    base_url = sys.argv[1].rstrip("/")
    print(f"Running consistency tests against: {base_url}\n")

    all_results = {
        "read_after_write": test_read_after_write(base_url),
        "add_then_read": test_write_then_read_items(base_url),
        "rapid_updates": test_rapid_updates(base_url),
    }

    with open("consistency_test_results.json", "w") as f:
        json.dump(all_results, f, indent=2)
    print(f"\nFull results saved to consistency_test_results.json")


if __name__ == "__main__":
    main()
