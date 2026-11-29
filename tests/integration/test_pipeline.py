"""
Integration tests — verify the full telemetry pipeline:
Ingestion → RabbitMQ → Log/Metrics processing → Storage → Query
"""
import time
import uuid

import httpx
import pytest

from tests.conftest import (
    DASHBOARD_URL,
    LOGS_URL,
    METRICS_URL,
    ORDER_URL,
    PAYMENT_URL,
    QUERY_URL,
    USER_URL,
)


def _unique() -> str:
    return uuid.uuid4().hex[:8]


# ── 1. Ingestion service publishes messages ─────────────────────────────────

class TestIngestion:
    def test_ingest_log_accepted(self, ingest_client):
        r = ingest_client.post("/api/v1/telemetry/logs", json={
            "service_name": "test-integration",
            "level": "info",
            "message": f"integration test log {_unique()}",
        })
        assert r.status_code == 202
        assert "accepted" in r.json()["status"]

    def test_ingest_log_rejects_invalid_level(self, ingest_client):
        r = ingest_client.post("/api/v1/telemetry/logs", json={
            "service_name": "test",
            "level": "invalid",
            "message": "x",
        })
        assert r.status_code == 422

    def test_ingest_log_rejects_missing_body(self, ingest_client):
        r = ingest_client.post("/api/v1/telemetry/logs", json={})
        assert r.status_code in (400, 422)

    def test_ingest_metric_accepted(self, ingest_client):
        r = ingest_client.post("/api/v1/telemetry/metrics", json={
            "service_name": "test-integration",
            "metric_name": "response_time",
            "value": 123.45,
        })
        assert r.status_code == 202

    def test_ingest_trace_accepted(self, ingest_client):
        now = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        r = ingest_client.post("/api/v1/telemetry/traces", json={
            "trace_id": f"trace-{_unique()}",
            "service_name": "test-integration",
            "operation_name": "TestOperation",
            "start_time": now,
            "end_time": now,
            "status": "ok",
        })
        assert r.status_code == 202

    def test_ingest_log_rejects_malformed_json(self, ingest_client):
        r = ingest_client.post(
            "/api/v1/telemetry/logs",
            content=b"{not-json",
            headers={"Content-Type": "application/json"},
        )
        assert r.status_code == 400


# ── 2. Log service processes and stores logs ─────────────────────────────────

class TestLogProcessing:
    def test_log_arrives_after_ingest(self, ingest_client, logs_client):
        marker = f"pytest-marker-{_unique()}"
        r = ingest_client.post("/api/v1/telemetry/logs", json={
            "service_name": "test-integration",
            "level": "info",
            "message": marker,
        })
        assert r.status_code == 202

        # Poll until the log appears (consumer + DB write is async)
        found = False
        for _ in range(20):
            resp = logs_client.get("/api/v1/logs", params={
                "service": "test-integration",
                "search": marker,
                "limit": 5,
            })
            if resp.status_code == 200 and resp.json().get("total", 0) > 0:
                found = True
                break
            time.sleep(0.5)
        assert found, f"ingested log with marker {marker} never appeared"

    def test_log_level_filtering(self, ingest_client, logs_client):
        # Ingest an error log
        r = ingest_client.post("/api/v1/telemetry/logs", json={
            "service_name": "test-levels",
            "level": "error",
            "message": "an error for filtering",
        })
        assert r.status_code == 202

        time.sleep(2)
        resp = logs_client.get("/api/v1/logs", params={
            "service": "test-levels",
            "level": "error",
            "limit": 5,
        })
        assert resp.status_code == 200
        data = resp.json().get("data", [])
        assert all(log["level"] == "error" for log in data)
        assert len(data) > 0

    def test_log_time_range_filter(self, logs_client):
        from_time = "2020-01-01T00:00:00Z"
        resp = logs_client.get("/api/v1/logs", params={"from": from_time, "limit": 5})
        assert resp.status_code == 200
        assert isinstance(resp.json().get("data"), list)


# ── 3. Metrics service aggregates correctly ───────────────────────────────────

class TestMetricsAggregation:
    def test_metrics_arrive_and_aggregate(self, ingest_client, metrics_client):
        for i in range(10):
            ingest_client.post("/api/v1/telemetry/metrics", json={
                "service_name": "test-metrics",
                "metric_name": "response_time",
                "value": 100.0 + i,
            })

        # Allow aggregation window to process
        time.sleep(8)
        resp = metrics_client.get("/api/v1/metrics/aggregations", params={
            "service": "test-metrics",
            "metric": "response_time",
            "limit": 5,
        })
        assert resp.status_code == 200
        data = resp.json().get("data", [])
        assert len(data) > 0, "expected aggregated metrics"
        first = data[0]
        assert first["count"] >= 10
        assert first["min"] == 100.0
        assert first["max"] == 109.0
        expected_avg = sum(100.0 + i for i in range(10)) / 10
        assert abs(first["avg"] - expected_avg) < 1.0

    def test_p95_computed(self, ingest_client, metrics_client):
        for i in range(20):
            ingest_client.post("/api/v1/telemetry/metrics", json={
                "service_name": "test-p95",
                "metric_name": "response_time",
                "value": 100.0 + i * 10,
            })
        time.sleep(8)
        resp = metrics_client.get("/api/v1/metrics/aggregations", params={
            "service": "test-p95", "metric": "response_time",
        })
        data = resp.json().get("data", [])
        assert len(data) > 0
        assert data[0]["p95"] >= 100.0


# ── 4. Sample apps — service-to-service communication ─────────────────────────

class TestSampleApps:
    def test_user_service_health(self):
        r = httpx.get(f"{USER_URL}/health", timeout=5)
        assert r.status_code == 200
        assert r.json()["service"] == "user-service"

    def test_list_users(self):
        r = httpx.get(f"{USER_URL}/users", timeout=5)
        assert r.status_code == 200
        assert r.json()["total"] >= 3

    def test_get_user(self):
        r = httpx.get(f"{USER_URL}/users/u-1", timeout=5)
        assert r.status_code == 200
        assert r.json()["id"] == "u-1"

    def test_list_products(self):
        r = httpx.get("http://localhost:9002/products", timeout=5)
        assert r.status_code == 200
        assert r.json()["total"] >= 3

    def test_create_order_full_workflow(self, order_client):
        r = order_client.post("/orders", json={
            "user_id": "u-1",
            "product_id": "p-1",
            "quantity": 1,
            "amount": 79.99,
        })
        assert r.status_code in (200, 201)
        body = r.json()
        assert "trace_id" in body
        assert body["order"]["status"] == "confirmed"
        assert body["payment"]["status"] == "success"


# ── 5. Query API aggregation layer ────────────────────────────────────────────

class TestQueryAPI:
    def test_query_logs(self, query_client):
        resp = query_client.get("/api/v1/query/logs", params={"limit": 5})
        assert resp.status_code == 200
        assert isinstance(resp.json().get("data"), list)

    def test_query_metrics(self, query_client):
        resp = query_client.get("/api/v1/query/metrics", params={"limit": 5})
        assert resp.status_code == 200

    def test_service_health(self, query_client):
        resp = query_client.get("/api/v1/services/health")
        assert resp.status_code == 200
        services = resp.json().get("services", [])
        assert len(services) >= 4
        # All core services should be reachable in test environment
        for svc in services:
            assert "name" in svc
            assert "reachable" in svc


# ── 6. Alert lifecycle ────────────────────────────────────────────────────────

class TestAlerts:
    def test_anomaly_and_alert_flow(self, ingest_client, anomaly_client):
        """Trigger an error burst via payment simulation, then check alerts."""
        # Send enough error logs to trip the error-rate detector
        for i in range(60):
            ingest_client.post("/api/v1/telemetry/logs", json={
                "service_name": "test-alert",
                "level": "error",
                "message": f"simulated error {i}",
            })
        # Send fewer info logs — majority are errors
        for i in range(5):
            ingest_client.post("/api/v1/telemetry/logs", json={
                "service_name": "test-alert",
                "level": "info",
                "message": f"info {i}",
            })

        # Wait for anomaly detection cycle (up to 40s)
        alert_found = False
        for _ in range(40):
            r = anomaly_client.get("/api/v1/alerts", params={"status": "open", "limit": 20})
            if r.status_code == 200:
                alerts = r.json().get("data", [])
                if any(a.get("severity") in ("high", "critical") for a in alerts):
                    alert_found = True
                    break
            time.sleep(1)

        assert alert_found, "expected anomaly detection to generate an alert"

    def test_alert_acknowledge_and_resolve(self, anomaly_client):
        r = anomaly_client.get("/api/v1/alerts", params={"limit": 1})
        data = r.json().get("data", [])
        if not data:
            pytest.skip("no alerts to acknowledge — run test_anomaly_and_alert_flow first")
        alert_id = data[0]["id"]

        r2 = anomaly_client.patch(
            f"/api/v1/alerts/{alert_id}/status",
            json={"status": "acknowledged"},
        )
        assert r2.status_code == 200

        r3 = anomaly_client.patch(
            f"/api/v1/alerts/{alert_id}/status",
            json={"status": "resolved"},
        )
        assert r3.status_code == 200

    def test_invalid_alert_status_rejected(self, anomaly_client):
        r = anomaly_client.get("/api/v1/alerts", params={"limit": 1})
        data = r.json().get("data", [])
        if not data:
            pytest.skip("no alerts available")
        r2 = anomaly_client.patch(
            f"/api/v1/alerts/{data[0]['id']}/status",
            json={"status": "bogus-status"},
        )
        assert r2.status_code == 422
