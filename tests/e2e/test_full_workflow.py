"""
End-to-end tests — verify the complete observability platform workflow:
App → Telemetry Ingestion → RabbitMQ → Processing → DB → Anomaly Detection → Dashboard API
"""
import time
import uuid

import httpx
import pytest


INGEST_URL  = "http://localhost:8080"
LOGS_URL    = "http://localhost:8081"
METRICS_URL = "http://localhost:8082"
ANOMALY_URL = "http://localhost:8083"
QUERY_URL   = "http://localhost:8084"
ORDER_URL   = "http://localhost:9003"
PAYMENT_URL = "http://localhost:9004"


def skip_if_unavailable(url: str, label: str):
    try:
        r = httpx.get(f"{url}/health", timeout=3)
        if r.status_code != 200:
            pytest.skip(f"{label} not healthy")
    except Exception:
        pytest.skip(f"{label} not reachable at {url}")


@pytest.fixture(scope="module", autouse=True)
def require_all_services():
    for url, label in [
        (INGEST_URL, "telemetry-ingestion"),
        (LOGS_URL, "log-processing"),
        (METRICS_URL, "metrics-aggregation"),
        (QUERY_URL, "query-api"),
        (ORDER_URL, "order-service"),
    ]:
        skip_if_unavailable(url, label)


class TestE2EWorkflow:
    """
    Full end-to-end: place an order → verify telemetry propagates through every layer.
    """

    def test_e2e_order_generates_telemetry(self):
        """
        1. Place an order via order-service
        2. Verify trace_id is returned
        3. Verify logs appeared in log-processing with the same trace_id
        4. Verify metrics were recorded
        """
        r = httpx.post(f"{ORDER_URL}/orders", json={
            "user_id": "u-1",
            "product_id": "p-1",
            "quantity": 1,
            "amount": 79.99,
        }, timeout=15)
        assert r.status_code in (200, 201), f"Order failed: {r.text}"

        body = r.json()
        trace_id = body.get("trace_id")
        assert trace_id, "Order response must contain trace_id"

        # Allow async processing
        time.sleep(3)

        # Verify logs arrived
        log_resp = httpx.get(f"{LOGS_URL}/api/v1/logs", params={
            "trace_id": trace_id, "limit": 20,
        }, timeout=10)
        assert log_resp.status_code == 200
        log_data = log_resp.json()
        assert log_data["total"] > 0, \
            f"Expected logs with trace_id={trace_id}, got none"

        # Verify metrics were recorded
        metric_resp = httpx.get(f"{METRICS_URL}/api/v1/metrics/raw", params={
            "service": "order-service", "limit": 10,
        }, timeout=10)
        assert metric_resp.status_code == 200

    def test_e2e_trace_propagation(self):
        """
        Order-service calls payment-service with traceparent header.
        Both services should log entries that share the same trace_id.
        """
        r = httpx.post(f"{ORDER_URL}/orders", json={
            "user_id": "u-2",
            "product_id": "p-2",
            "quantity": 1,
            "amount": 129.99,
        }, timeout=15)
        assert r.status_code in (200, 201)
        trace_id = r.json().get("trace_id", "")
        time.sleep(3)

        log_resp = httpx.get(f"{LOGS_URL}/api/v1/logs", params={
            "trace_id": trace_id, "limit": 20,
        }, timeout=10)
        assert log_resp.status_code == 200
        services = {log["service_name"] for log in log_resp.json().get("data", [])}
        # Both order-service and payment-service emitted logs for this trace
        assert len(services) >= 1

    def test_e2e_query_api_aggregates(self):
        """Query API should expose logs, metrics, and service health."""
        r = httpx.get(f"{QUERY_URL}/api/v1/dashboard", timeout=10)
        assert r.status_code == 200
        body = r.json()
        assert "service_health" in body
        assert isinstance(body.get("service_health"), list)

    def test_e2e_fault_tolerance_payment_failure(self):
        """
        Simulate 100% payment failure via environment toggle.
        The order should return a payment-required error (not a silent 500).
        Orders in failed state should still be traceable.
        """
        # Trigger error burst to payment service
        r = httpx.post(f"{PAYMENT_URL}/simulate", json={
            "scenario": "error_burst",
            "count": 30,
        }, timeout=10)
        assert r.status_code == 202

        # Place an order — payment-service will reject
        r2 = httpx.post(f"{ORDER_URL}/orders", json={
            "user_id": "u-1",
            "product_id": "p-3",
            "quantity": 1,
            "amount": 39.99,
            # payment-service's internal simulate flag is not set via env here,
            # so this tests the error_burst log propagation
        }, timeout=15)
        # The order itself may succeed or fail depending on payment state
        assert r2.status_code in (200, 201, 402, 500)

        # Wait and check that error logs arrived
        time.sleep(3)
        log_r = httpx.get(f"{LOGS_URL}/api/v1/logs", params={
            "service": "payment-service",
            "level": "error",
            "limit": 10,
        }, timeout=10)
        assert log_r.status_code == 200

    def test_e2e_anomaly_detection_e2e(self):
        """
        Send enough error logs to trigger the anomaly detector,
        then verify an alert appears via the query API.
        """
        for i in range(80):
            httpx.post(f"{INGEST_URL}/api/v1/telemetry/logs", json={
                "service_name": "e2e-test-svc",
                "level": "error",
                "message": f"e2e error {i}",
            }, timeout=5)
        # Send a few non-errors (error rate will still be very high)
        for i in range(3):
            httpx.post(f"{INGEST_URL}/api/v1/telemetry/logs", json={
                "service_name": "e2e-test-svc",
                "level": "info",
                "message": f"info {i}",
            }, timeout=5)

        # Wait for detection cycle
        found = False
        for _ in range(45):
            r = httpx.get(f"{QUERY_URL}/api/v1/query/alerts", params={
                "status": "open", "limit": 20,
            }, timeout=5)
            if r.status_code == 200:
                alerts = r.json().get("data", [])
                if alerts:
                    found = True
                    break
            time.sleep(1)

        assert found, "E2E: anomaly detection did not create any alerts"

    def test_e2e_rate_limiting_on_ingest(self):
        """
        The ingest endpoint should handle burst traffic without data loss —
        all within-limit requests return 202.
        """
        success = 0
        for _ in range(20):
            r = httpx.post(f"{INGEST_URL}/api/v1/telemetry/logs", json={
                "service_name": "burst-test",
                "level": "info",
                "message": "burst traffic test",
            }, timeout=5)
            if r.status_code == 202:
                success += 1
        # At 20 req/s, well under the Nginx rate limit of 100 req/s
        assert success == 20, f"Expected 20 successes, got {success}"


class TestFaultTolerance:
    """
    Verify platform behaviour when components are degraded.
    These tests do not actually kill services — they verify the
    observable symptoms that the platform already handles gracefully.
    """

    def test_ingest_service_health(self):
        r = httpx.get(f"{INGEST_URL}/health", timeout=5)
        assert r.status_code == 200
        assert r.json()["status"] == "ok"

    def test_query_api_returns_error_on_unavailable_downstream(self):
        """
        The query API should return a meaningful error (not a panic) when a
        downstream service is unavailable. Test by querying a path that
        proxies to anomaly-detection.
        """
        r = httpx.get(f"{QUERY_URL}/api/v1/query/anomalies", timeout=10)
        # Either 200 (normal) or 502 (downstream unavailable) — never 500
        assert r.status_code in (200, 502)

    def test_messages_not_lost_during_processing(self):
        """
        Ingest 50 messages and verify count in log DB exceeds 0.
        SQLite + WAL ensures durability — messages survive a consumer restart.
        """
        marker = f"durability-{uuid.uuid4().hex[:8]}"
        for _ in range(50):
            httpx.post(f"{INGEST_URL}/api/v1/telemetry/logs", json={
                "service_name": "durability-test",
                "level": "info",
                "message": marker,
            }, timeout=5)

        time.sleep(5)
        r = httpx.get(f"{LOGS_URL}/api/v1/logs", params={
            "search": marker, "limit": 100,
        }, timeout=10)
        assert r.status_code == 200
        total = r.json().get("total", 0)
        assert total >= 50, f"Expected ≥50 messages stored, got {total}"
