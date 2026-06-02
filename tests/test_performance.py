#!/usr/bin/env python3
"""
HW8 Performance Test Script
Runs exactly 150 operations: 50 create, 50 add_items, 50 get_cart
Saves results to mysql_test_results.json or dynamodb_test_results.json

Usage:
    python3 test_performance.py <SERVER_URL> <output_file>

Examples:
    python3 test_performance.py http://<server-ip>:8080 mysql_test_results.json
    python3 test_performance.py http://<server-ip>:8080 dynamodb_test_results.json
"""

import requests
import json
import time
import sys
from datetime import datetime, timezone


def run_test(base_url, output_file):
    results = []
    cart_ids = []

    print(f"Testing against: {base_url}")
    print(f"Output file: {output_file}")
    print("=" * 60)

    # ----------------------------------------------------------------
    # Phase 1: Create 50 shopping carts
    # ----------------------------------------------------------------
    print("\n[Phase 1] Creating 50 shopping carts...")
    for i in range(50):
        customer_id = i + 1
        payload = {"customer_id": customer_id}

        start = time.time()
        try:
            r = requests.post(
                f"{base_url}/shopping-carts",
                json=payload,
                timeout=30
            )
            elapsed_ms = (time.time() - start) * 1000
            success = r.status_code in [200, 201]
            status_code = r.status_code

            # Capture the cart_id from the response
            if success:
                body = r.json()
                cart_id = body.get("shopping_cart_id")
                cart_ids.append(cart_id)
            else:
                cart_ids.append(None)
                print(f"  WARN: Create cart #{i+1} failed: {r.status_code} {r.text[:100]}")

        except Exception as e:
            elapsed_ms = (time.time() - start) * 1000
            success = False
            status_code = 0
            cart_ids.append(None)
            print(f"  ERROR: Create cart #{i+1}: {e}")

        results.append({
            "operation": "create_cart",
            "response_time": round(elapsed_ms, 2),
            "success": success,
            "status_code": status_code,
            "timestamp": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        })

    successful_carts = [cid for cid in cart_ids if cid is not None]
    print(f"  Created {len(successful_carts)}/50 carts successfully")

    # ----------------------------------------------------------------
    # Phase 2: Add items to 50 carts
    # ----------------------------------------------------------------
    print("\n[Phase 2] Adding items to 50 carts...")
    for i in range(50):
        # Use a valid cart_id if available, otherwise try sequential
        if i < len(successful_carts):
            cart_id = successful_carts[i]
        else:
            cart_id = i + 1  # fallback

        payload = {
            "product_id": 100 + i,
            "quantity": (i % 5) + 1  # quantities 1-5
        }

        start = time.time()
        try:
            r = requests.post(
                f"{base_url}/shopping-carts/{cart_id}/items",
                json=payload,
                timeout=30
            )
            elapsed_ms = (time.time() - start) * 1000
            success = r.status_code in [200, 204]
            status_code = r.status_code

            if not success:
                print(f"  WARN: Add items cart #{cart_id} failed: {r.status_code} {r.text[:100]}")

        except Exception as e:
            elapsed_ms = (time.time() - start) * 1000
            success = False
            status_code = 0
            print(f"  ERROR: Add items cart #{cart_id}: {e}")

        results.append({
            "operation": "add_items",
            "response_time": round(elapsed_ms, 2),
            "success": success,
            "status_code": status_code,
            "timestamp": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        })

    add_successes = sum(1 for r in results if r["operation"] == "add_items" and r["success"])
    print(f"  Added items to {add_successes}/50 carts successfully")

    # ----------------------------------------------------------------
    # Phase 3: Retrieve 50 carts
    # ----------------------------------------------------------------
    print("\n[Phase 3] Retrieving 50 carts...")
    for i in range(50):
        if i < len(successful_carts):
            cart_id = successful_carts[i]
        else:
            cart_id = i + 1

        start = time.time()
        try:
            r = requests.get(
                f"{base_url}/shopping-carts/{cart_id}",
                timeout=30
            )
            elapsed_ms = (time.time() - start) * 1000
            success = r.status_code == 200
            status_code = r.status_code

            if not success:
                print(f"  WARN: Get cart #{cart_id} failed: {r.status_code}")

        except Exception as e:
            elapsed_ms = (time.time() - start) * 1000
            success = False
            status_code = 0
            print(f"  ERROR: Get cart #{cart_id}: {e}")

        results.append({
            "operation": "get_cart",
            "response_time": round(elapsed_ms, 2),
            "success": success,
            "status_code": status_code,
            "timestamp": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        })

    get_successes = sum(1 for r in results if r["operation"] == "get_cart" and r["success"])
    print(f"  Retrieved {get_successes}/50 carts successfully")

    # ----------------------------------------------------------------
    # Save results
    # ----------------------------------------------------------------
    with open(output_file, "w") as f:
        json.dump(results, f, indent=2)

    print(f"\n{'=' * 60}")
    print(f"Results saved to: {output_file}")
    print(f"Total operations: {len(results)}")

    # Quick summary stats
    for op in ["create_cart", "add_items", "get_cart"]:
        op_results = [r for r in results if r["operation"] == op]
        times = [r["response_time"] for r in op_results if r["success"]]
        successes = sum(1 for r in op_results if r["success"])
        if times:
            avg = sum(times) / len(times)
            times_sorted = sorted(times)
            p50 = times_sorted[len(times_sorted) // 2]
            p95_idx = int(len(times_sorted) * 0.95)
            p95 = times_sorted[min(p95_idx, len(times_sorted) - 1)]
            print(f"\n  {op}:")
            print(f"    Success: {successes}/50")
            print(f"    Avg: {avg:.2f}ms | P50: {p50:.2f}ms | P95: {p95:.2f}ms")
        else:
            print(f"\n  {op}: No successful operations")


def main():
    if len(sys.argv) != 3:
        print("Usage: python3 test_performance.py <SERVER_URL> <output_file>")
        print("  Example: python3 test_performance.py http://<server-ip>:8080 mysql_test_results.json")
        sys.exit(1)

    base_url = sys.argv[1].rstrip("/")
    output_file = sys.argv[2]

    # Quick health check
    print("Running health check...")
    try:
        r = requests.get(f"{base_url}/health", timeout=10)
        print(f"  Health: {r.json()}")
    except Exception as e:
        print(f"  WARNING: Health check failed: {e}")
        print("  Proceeding with tests anyway...")

    run_test(base_url, output_file)


if __name__ == "__main__":
    main()
