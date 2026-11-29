"""
Shared pytest fixtures for all test layers.
Services are assumed to be running locally (started by CI or manually).
"""
import os
import time

import httpx
import pytest


# ── Service base URLs ─────────────────────────────────────────────────────────
INGEST_URL   = os.getenv("INGEST_URL",   "http://localhost:8080")
LOGS_URL     = os.getenv("LOGS_URL",     "http://localhost:8081")
METRICS_URL  = os.getenv("METRICS_URL",  "http://localhost:8082")
ANOMALY_URL  = os.getenv("ANOMALY_URL",  "http://localhost:8083")
QUERY_URL    = os.getenv("QUERY_URL",    "http://localhost:8084")
DASHBOARD_URL= os.getenv("DASHBOARD_URL","http://localhost:8085")
USER_URL     = os.getenv("USER_URL",     "http://localhost:9001")
PRODUCT_URL  = os.getenv("PRODUCT_URL",  "http://localhost:9002")
ORDER_URL    = os.getenv("ORDER_URL",    "http://localhost:9003")
PAYMENT_URL  = os.getenv("PAYMENT_URL",  "http://localhost:9004")


def wait_for_service(url: str, retries: int = 20, delay: float = 0.5) -> bool:
    """Poll a /health endpoint until it returns 200 or retries are exhausted."""
    for _ in range(retries):
        try:
            r = httpx.get(f"{url}/health", timeout=3)
            if r.status_code == 200:
                return True
        except Exception:
            pass
        time.sleep(delay)
    return False


@pytest.fixture(scope="session")
def ingest_client():
    if not wait_for_service(INGEST_URL):
        pytest.skip(f"telemetry-ingestion not available at {INGEST_URL}")
    return httpx.Client(base_url=INGEST_URL, timeout=10)


@pytest.fixture(scope="session")
def logs_client():
    if not wait_for_service(LOGS_URL):
        pytest.skip(f"log-processing not available at {LOGS_URL}")
    return httpx.Client(base_url=LOGS_URL, timeout=10)


@pytest.fixture(scope="session")
def metrics_client():
    if not wait_for_service(METRICS_URL):
        pytest.skip(f"metrics-aggregation not available at {METRICS_URL}")
    return httpx.Client(base_url=METRICS_URL, timeout=10)


@pytest.fixture(scope="session")
def anomaly_client():
    if not wait_for_service(ANOMALY_URL):
        pytest.skip(f"anomaly-detection not available at {ANOMALY_URL}")
    return httpx.Client(base_url=ANOMALY_URL, timeout=10)


@pytest.fixture(scope="session")
def query_client():
    if not wait_for_service(QUERY_URL):
        pytest.skip(f"query-api not available at {QUERY_URL}")
    return httpx.Client(base_url=QUERY_URL, timeout=10)


@pytest.fixture(scope="session")
def order_client():
    if not wait_for_service(ORDER_URL):
        pytest.skip(f"order-service not available at {ORDER_URL}")
    return httpx.Client(base_url=ORDER_URL, timeout=15)


@pytest.fixture(scope="session")
def payment_client():
    if not wait_for_service(PAYMENT_URL):
        pytest.skip(f"payment-service not available at {PAYMENT_URL}")
    return httpx.Client(base_url=PAYMENT_URL, timeout=15)
