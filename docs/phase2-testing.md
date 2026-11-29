# Phase 2 Testing Documentation

## Prerequisites

```bash
docker compose up --build    # starts everything
```

Wait until all health checks pass (about 30–60 seconds for RabbitMQ).

---

## 1. Verify Service Health

```bash
# Platform services
curl http://localhost:8080/health  # telemetry-ingestion
curl http://localhost:8081/health  # log-processing
curl http://localhost:8082/health  # metrics-aggregation
curl http://localhost:8083/health  # anomaly-detection
curl http://localhost:8084/health  # query-api

# Sample apps
curl http://localhost:9001/health  # user-service
curl http://localhost:9002/health  # product-service
curl http://localhost:9003/health  # order-service
curl http://localhost:9004/health  # payment-service

# Combined health view
curl http://localhost:8084/api/v1/services/health
```

---

## 2. Normal Workflow (Happy Path)

### Step 1 — Inspect available users and products
```bash
curl http://localhost:9001/users
curl http://localhost:9002/products
```

### Step 2 — Place an order (triggers the full workflow)
```bash
curl -X POST http://localhost:9003/orders \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "u-1",
    "product_id": "p-1",
    "quantity": 2,
    "amount": 159.98
  }'
```

**What happens internally:**
1. Order service checks product p-1 availability via `GET /products/p-1/availability`.
2. Order record created in order-service.
3. Order service calls payment service `POST /payments` with trace context headers injected.
4. Payment service processes payment, returns success/failure.
5. Order service updates order status and responds.
6. Each step emits structured logs, metrics, and OTel spans.

### Step 3 — Verify telemetry arrived

```bash
# Logs from the workflow
curl "http://localhost:8081/api/v1/logs?limit=20"

# Response time metrics
curl "http://localhost:8082/api/v1/metrics/aggregations?metric=response_time"

# Dashboard snapshot
curl http://localhost:8084/api/v1/dashboard
```

---

## 3. Trace Propagation Verification

The order service injects W3C `traceparent` headers when calling the payment service.
Verify the same trace_id appears across both services' logs:

```bash
# 1. Place an order and capture the trace_id from the response
TRACE_ID=$(curl -s -X POST http://localhost:9003/orders \
  -H "Content-Type: application/json" \
  -d '{"user_id":"u-2","product_id":"p-2","quantity":1,"amount":129.99}' \
  | grep -o '"trace_id":"[^"]*"' | cut -d'"' -f4)

echo "Trace ID: $TRACE_ID"

# 2. Query logs for that trace across all services
curl "http://localhost:8081/api/v1/logs?trace_id=$TRACE_ID"
```

Both `order-service` and `payment-service` log entries should share the same `trace_id`.

---

## 4. Direct Telemetry Ingestion Tests

### Send a log directly
```bash
curl -X POST http://localhost:8080/api/v1/telemetry/logs \
  -H "Content-Type: application/json" \
  -d '{
    "service_name": "test-service",
    "level": "error",
    "message": "test error log from manual test",
    "timestamp": "2026-11-28T10:00:00Z",
    "trace_id": "abc123def456",
    "metadata": {"test": "true"}
  }'
```

### Send a metric directly
```bash
curl -X POST http://localhost:8080/api/v1/telemetry/metrics \
  -H "Content-Type: application/json" \
  -d '{
    "service_name": "test-service",
    "metric_name": "response_time",
    "value": 4500,
    "unit": "ms",
    "timestamp": "2026-11-28T10:00:00Z"
  }'
```

### Send a trace directly
```bash
curl -X POST http://localhost:8080/api/v1/telemetry/traces \
  -H "Content-Type: application/json" \
  -d '{
    "trace_id": "trace-test-001",
    "service_name": "test-service",
    "operation_name": "TestOperation",
    "start_time": "2026-11-28T10:00:00Z",
    "end_time": "2026-11-28T10:00:04.5Z",
    "status": "error"
  }'
```

---

## 5. Failure Simulation Scenarios

### Scenario A — Payment Failures (triggers error_rate anomaly)

```bash
# Start simulation stack
docker compose -f docker-compose.yml -f docker-compose.simulate.yml up -d payment-service

# Generate traffic to trigger failures
for i in {1..20}; do
  curl -s -X POST http://localhost:9003/orders \
    -H "Content-Type: application/json" \
    -d "{\"user_id\":\"u-1\",\"product_id\":\"p-1\",\"quantity\":1,\"amount\":79.99}" > /dev/null
  sleep 0.5
done

# Check anomalies (wait ~30s for detection cycle)
sleep 35
curl "http://localhost:8083/api/v1/anomalies?type=error_rate"
curl "http://localhost:8083/api/v1/alerts?status=open"
```

### Scenario B — Slow Database (triggers high_response_time anomaly)

```bash
docker compose -f docker-compose.yml -f docker-compose.simulate.yml up -d order-service

# Make a few requests that will be slow
curl http://localhost:9003/orders
curl "http://localhost:9001/users/u-1"

# Check response_time metrics
curl "http://localhost:8082/api/v1/metrics/aggregations?metric=db.query.duration"

# Wait for anomaly detection
sleep 35
curl "http://localhost:8083/api/v1/anomalies?type=high_response_time"
```

### Scenario C — High Traffic Burst

```bash
# Trigger via payment service simulation endpoint
curl -X POST http://localhost:9004/simulate \
  -H "Content-Type: application/json" \
  -d '{"scenario": "high_traffic", "count": 100}'

# Check logs volume
sleep 5
curl "http://localhost:8081/api/v1/logs?service=payment-service&limit=50"
```

### Scenario D — HTTP 500 Errors

```bash
docker compose -f docker-compose.yml -f docker-compose.simulate.yml up -d order-service

# Every order request will return 500
curl -X POST http://localhost:9003/orders \
  -H "Content-Type: application/json" \
  -d '{"user_id":"u-1","product_id":"p-1","quantity":1,"amount":79.99}'
# Expected: {"error":"Internal Server Error","message":"simulated internal server error"}

# Verify error logs
curl "http://localhost:8081/api/v1/logs?service=order-service&level=error&limit=10"
```

### Scenario E — Error Burst

```bash
curl -X POST http://localhost:9004/simulate \
  -H "Content-Type: application/json" \
  -d '{"scenario": "error_burst", "count": 50}'

# Wait for error_rate anomaly
sleep 35
curl "http://localhost:8083/api/v1/anomalies?severity=high"
```

---

## 6. Query API Validation

```bash
# Full dashboard
curl http://localhost:8084/api/v1/dashboard | python3 -m json.tool

# Logs with time-range filter
FROM=$(date -u -d '1 hour ago' +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v-1H +%Y-%m-%dT%H:%M:%SZ)
curl "http://localhost:8084/api/v1/query/logs?from=$FROM&limit=20"

# Metrics
curl "http://localhost:8084/api/v1/query/metrics?metric=response_time"

# Open alerts
curl "http://localhost:8084/api/v1/query/alerts?status=open"
```

---

## 7. RabbitMQ Queue Monitoring

Open the RabbitMQ management UI: http://localhost:15672 (guest/guest)

Expected queues:
- `logs_queue` — log events from ingestion
- `metrics_queue` — metric events from ingestion
- `traces_queue` — trace events from ingestion
- `dlq.logs`, `dlq.metrics`, `dlq.traces` — dead-letter queues

Under normal operation the message counts in the main queues should be near zero (messages are consumed quickly). Under heavy load you may see transient backlog.

---

## 8. Vector Telemetry Verification

```bash
# Check Vector is running
curl http://localhost:8686/health

# View Vector internal metrics
curl http://localhost:8686/metrics

# Send a test event via Vector's HTTP source
curl -X POST http://localhost:8687 \
  -H "Content-Type: application/json" \
  -H "X-Service-Name: vector-test" \
  -d '{
    "telemetry_type": "log",
    "service_name": "vector-test",
    "level": "info",
    "message": "test event via Vector HTTP source"
  }'
```

---

## 9. Alert Lifecycle Test

```bash
# 1. Generate an anomaly
curl -X POST http://localhost:9004/simulate \
  -H "Content-Type: application/json" \
  -d '{"scenario": "error_burst", "count": 60}'

sleep 35

# 2. List open alerts
ALERT_ID=$(curl -s "http://localhost:8083/api/v1/alerts?status=open&limit=1" \
  | grep -o '"id":[0-9]*' | head -1 | cut -d: -f2)

echo "Alert ID: $ALERT_ID"

# 3. Acknowledge the alert
curl -X PATCH "http://localhost:8083/api/v1/alerts/$ALERT_ID/status" \
  -H "Content-Type: application/json" \
  -d '{"status": "acknowledged"}'

# 4. Resolve it
curl -X PATCH "http://localhost:8083/api/v1/alerts/$ALERT_ID/status" \
  -H "Content-Type: application/json" \
  -d '{"status": "resolved"}'

# 5. Confirm lifecycle
curl "http://localhost:8083/api/v1/alerts/$ALERT_ID" 2>/dev/null || \
  curl "http://localhost:8083/api/v1/alerts?limit=5"
```

---

## Expected Test Results

| Test | Expected Outcome |
|---|---|
| Happy-path order | 201 Created, trace_id in both order and payment logs |
| Shared trace_id | Same trace_id in order-service and payment-service logs |
| Payment failure 40% | `anomalies` table has `type=error_rate` within 60s |
| Slow DB 2500ms | `anomalies` table has `type=high_response_time` within 60s |
| Error burst 60 logs | `alerts` table has `status=open` severity=high within 60s |
| High traffic burst | Metric `payment.requests` count > 100 in metrics-aggregation |
| Alert acknowledge | Alert `status` changes to `acknowledged` |
| Out-of-stock product | 409 Conflict from order-service, warning log in log-processing |
