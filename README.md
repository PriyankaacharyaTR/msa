# Distributed Observability Platform

A lightweight, self-hosted alternative to Datadog and Grafana Cloud.  
Applications send logs, metrics, and traces to the platform, which detects anomalies and surfaces them through a live Datastar dashboard.

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│  Sample E-commerce Apps (Phase 2)                                   │
│  user-service :9001 → product-service :9002                         │
│         ↓                     ↓                                     │
│  order-service :9003  →  payment-service :9004                      │
│         │ structured logs, metrics, OTel spans                      │
└─────────┬──────────────────────────────────────┬────────────────────┘
          │  POST /api/v1/telemetry/*             │  OTLP/HTTP :4318
          ▼                                       ▼
┌─────────────────────┐             ┌─────────────────────┐
│ Telemetry Ingestion │             │   OTel Collector    │
│    :8080            │             │   :4317 / :4318     │
│  Validates &        │             │  Receives OTLP,     │
│  publishes to       │             │  forwards spans     │
│  RabbitMQ           │             └─────────────────────┘
└──────────┬──────────┘
           │  amqp://
           ▼
┌──────────────────────────────────────────┐
│              RabbitMQ :5672              │
│  logs_queue │ metrics_queue │ traces_queue│
│  + dead-letter queues (dlq.*)            │
└──────┬───────────────┬───────────────────┘
       │               │
       ▼               ▼
┌─────────────┐  ┌──────────────────┐
│Log Processing│  │Metrics Aggregation│
│ :8081       │  │ :8082             │
│ Normalises  │  │ avg/min/max/P95   │
│ SQLite logs │  │ per time window   │
└──────┬──────┘  └────────┬──────────┘
       │                  │  polls every 30s
       └──────────────────┤
                          ▼
                 ┌─────────────────────┐
                 │ Anomaly Detection   │
                 │ :8083               │
                 │ 6 rule types        │
                 │ SQLite alerts       │
                 └──────────┬──────────┘
                            │
                            ▼
                 ┌─────────────────────┐
                 │  Query & Dashboard  │
                 │  API :8084          │
                 │  Unified read facade│
                 └──────────┬──────────┘
                            │
                            ▼
                 ┌─────────────────────┐
                 │  Datastar Dashboard │  ← http://localhost:8085
                 │  :8085              │  or http://localhost (Nginx)
                 │  6 pages, SSE live  │
                 └─────────────────────┘

Monitoring (separate stack, no circular dependency):
Prometheus :9090 ← cAdvisor + blackbox-exporter + RabbitMQ
Grafana    :3000 ← provisioned dashboards
```

---

## Technology Stack

| Layer | Technology |
|---|---|
| Backend services | Go 1.22 (standard library + Chi-compatible `net/http`) |
| Frontend | Datastar v0.20 (SSE-driven hypermedia), HTML, CSS |
| Message broker | RabbitMQ 3.13 — durable queues, dead-letter exchange |
| Database | SQLite (modernc.org/sqlite — pure Go, no CGo) |
| Telemetry collection | Vector 0.39, OpenTelemetry Go SDK v1.28 |
| Container runtime | Docker, Docker Compose |
| Orchestration | Kubernetes (Minikube/Kind), Helm 3 |
| CI/CD | GitHub Actions → GitHub Container Registry |
| Infrastructure monitoring | Prometheus 2.52, Grafana 11, cAdvisor, blackbox-exporter |

---

## Microservice Responsibilities

| Service | Port | Responsibility |
|---|---|---|
| `telemetry-ingestion` | 8080 | Validates incoming logs/metrics/traces; publishes to RabbitMQ queues |
| `log-processing` | 8081 | Consumes `logs_queue`; normalises, categorises, stores in SQLite |
| `metrics-aggregation` | 8082 | Consumes `metrics_queue`; computes avg/min/max/P95/P99 per time window |
| `anomaly-detection` | 8083 | Polls siblings every 30 s; 6 detection rules; deduplication; alert management |
| `query-api` | 8084 | Unified read facade — proxies to all three sibling services |
| `dashboard` | 8085 | Datastar frontend; SSE stream; 6 dashboard pages |

---

## Database Schema

Each service with SQLite persistence owns its own file.

### `logs.db` (log-processing)
```sql
services (id, name, status, last_seen_at, ...)
logs     (id, service_id, service_name, level, category,
          message, trace_id, span_id, metadata, timestamp)
-- FTS5 virtual table: logs_fts (message)
```

### `metrics.db` (metrics-aggregation)
```sql
services          (id, name, ...)
metrics           (id, service_id, metric_name, value, unit, labels, timestamp)
aggregated_metrics(id, service_name, metric_name, window_start, window_end,
                   count, sum_val, min_val, max_val, avg_val, p95, p99)
```

### `anomalies.db` (anomaly-detection)
```sql
anomalies (id, service_name, type, severity, description,
           metric_name, value, threshold, detected_at, resolved_at)
alerts    (id, anomaly_id, service_name, title, message,
           severity, status, created_at, updated_at, resolved_at)
thresholds(id, service_name, rule_type, threshold, enabled, updated_at)
```

---

## API Documentation

### Telemetry Ingestion `:8080`

| Method | Path | Body | Response |
|---|---|---|---|
| GET | `/health` | — | `{"status":"ok"}` |
| POST | `/api/v1/telemetry/logs` | `IngestLogRequest` | `202 Accepted` |
| POST | `/api/v1/telemetry/metrics` | `IngestMetricRequest` | `202 Accepted` |
| POST | `/api/v1/telemetry/traces` | `IngestTraceRequest` | `202 Accepted` |

**IngestLogRequest fields:** `service_name`, `level` (debug/info/warning/error/fatal), `message`, `timestamp` (RFC3339), `trace_id?`, `span_id?`, `metadata?`

### Log Processing `:8081`

| Method | Path | Params | Description |
|---|---|---|---|
| GET | `/health` | — | Health check |
| GET | `/api/v1/logs` | `service, level, category, search, trace_id, from, to, limit, offset` | Search logs |

### Metrics Aggregation `:8082`

| Method | Path | Params | Description |
|---|---|---|---|
| GET | `/health` | — | Health check |
| GET | `/api/v1/metrics/aggregations` | `service, metric, from, to, limit, offset` | Aggregated metrics |
| GET | `/api/v1/metrics/raw` | `service, metric, from, to, limit, offset` | Raw data points |

### Anomaly Detection `:8083`

| Method | Path | Params | Description |
|---|---|---|---|
| GET | `/health` | — | Health check |
| GET | `/api/v1/anomalies` | `service, type, severity, from, to, resolved, limit, offset` | List anomalies |
| GET | `/api/v1/alerts` | `service, status, severity, from, to, limit, offset` | List alerts |
| PATCH | `/api/v1/alerts/{id}/status` | body: `{"status":"acknowledged"\|"resolved"}` | Update alert |
| GET | `/api/v1/stats` | — | Anomaly/alert counts by severity/status |
| GET | `/api/v1/thresholds` | `service?` | List custom thresholds |
| POST | `/api/v1/thresholds` | `{service_name, rule_type, threshold, enabled}` | Upsert threshold |

### Query & Dashboard API `:8084`

| Method | Path | Description |
|---|---|---|
| GET | `/health` | Health check |
| GET | `/api/v1/services/health` | Probe all service health endpoints |
| GET | `/api/v1/dashboard` | Combined snapshot |
| GET | `/api/v1/query/logs` | Proxy to log-processing |
| GET | `/api/v1/query/metrics` | Proxy to metrics-aggregation |
| GET | `/api/v1/query/anomalies` | Proxy to anomaly-detection |
| GET | `/api/v1/query/alerts` | Proxy to anomaly-detection |

### Dashboard `:8085`

| Path | Description |
|---|---|
| `/` | Redirect to overview |
| `/overview` | Platform health, stats, recent alerts |
| `/services` | Per-service health cards |
| `/logs` | Log explorer with filters |
| `/metrics` | Metrics charts (Chart.js) |
| `/traces` | Trace list + waterfall |
| `/alerts` | Alert management with ack/resolve |
| `/api/sse` | SSE stream — pushes `overview` + `alerts` events every 10 s |
| `/api/*` | JSON API endpoints used by Datastar fragments |

---

## RabbitMQ Architecture

```
Default exchange (direct to queue by name)
  → logs_queue     → dlq.logs    (via dlq.exchange)
  → metrics_queue  → dlq.metrics
  → traces_queue   → dlq.traces

Queue properties (all queues):
  durable: true
  x-dead-letter-exchange: dlq.exchange
  x-dead-letter-routing-key: dlq.<name>
  x-message-ttl: 86400000ms (24 h)

Consumers:
  log-processing      ← logs_queue, traces_queue  (prefetch 10, manual ack)
  metrics-aggregation ← metrics_queue             (prefetch 10, manual ack)

Failed message handling:
  Nack(requeue=false) → routed to DLQ → inspectable via RabbitMQ UI
```

---

## Vector Configuration (`vector/vector.yaml`)

Three **sources:**
- `docker_logs` — Docker container log stream (excludes Vector + RabbitMQ containers)
- `app_log_files` — mounted JSON log files in `/var/log/apps/*.log`
- `http_telemetry` — HTTP push endpoint at `:8687`

Three **transforms:**
- JSON parsing, level normalisation, service-name extraction from container name
- Keyword-based categorisation (security/access/system/application)
- Debug-log filtering in production (`ENVIRONMENT=production`)

Three **sinks:** `POST /api/v1/telemetry/logs`, `/metrics`, `/traces` on the ingestion service, with 3 retries and batch limits.

---

## OpenTelemetry Integration

Each sample app imports `observability/shared/otel` and calls `otel.New()` at startup.

- **TracerProvider** — OTLP/HTTP exporter → OTel Collector `:4318` → telemetry-ingestion
- **MeterProvider** — OTLP/HTTP metric exporter, 15-second periodic reader
- **Propagation** — W3C TraceContext + Baggage (injected by `TraceMiddleware` and `NewTracedClient`)
- **Reporter** — Async fire-and-forget HTTP client that also sends directly to telemetry-ingestion for log/metric events (bypasses OTel pipeline)

Cross-service trace propagation: order-service calls payment-service with `traceparent` header injected by `NewTracedClient()`. Both services emit log entries with the same `trace_id`, which is visible on the Traces page.

---

## Docker Setup

```bash
# 1. Configure secrets
cp .env.example .env
# Edit .env — set RABBITMQ_USER, RABBITMQ_PASS

# 2. Start the full stack (builds all 10 images)
docker compose up --build

# 3. Access
open http://localhost          # dashboard via Nginx
open http://localhost:3000     # Grafana (admin/admin)
open http://localhost:15672    # RabbitMQ management (obsuser/password)

# 4. Verify health
curl http://localhost/health
curl http://localhost:8085/health
```

**Ports at a glance:**

| Service | Host port |
|---|---|
| Nginx (entry point) | 80 |
| Telemetry Ingestion | 8080 |
| Log Processing | 8081 |
| Metrics Aggregation | 8082 |
| Anomaly Detection | 8083 |
| Query API | 8084 |
| Dashboard | 8085 |
| RabbitMQ management | 15672 |
| OTel Collector HTTP | 4318 |
| Prometheus | 9090 |
| Grafana | 3000 |
| User Service | 9001 |
| Product Service | 9002 |
| Order Service | 9003 |
| Payment Service | 9004 |

---

## Kubernetes Deployment

### Quick start with Helm (Minikube)

```bash
# Start cluster
minikube start --cpus 4 --memory 6g
minikube addons enable ingress

# Build images into Minikube's Docker daemon
eval $(minikube docker-env)
docker build -f services/telemetry-ingestion/Dockerfile -t obs/telemetry-ingestion:latest .
# ... repeat for all 10 services

# Install
helm install obs ./helm/observability \
  --namespace observability --create-namespace \
  --set rabbitmq.password=your-password \
  --set ingress.host=observability.local

# Watch rollout
kubectl get pods -n observability -w

# Access
minikube tunnel &
# Add "127.0.0.1 observability.local" to /etc/hosts
open http://observability.local
```

### Quick start with raw manifests

```bash
# Edit k8s/infra/secret.yaml — replace base64 values
# echo -n "yourpassword" | base64

kubectl apply -f k8s/infra/
kubectl apply -f k8s/platform/
kubectl apply -f k8s/apps/
kubectl apply -f k8s/ingress/
```

---

## CI/CD Workflow

GitHub Actions at `.github/workflows/ci.yml` runs on every push and pull request:

| Stage | Tool | Description |
|---|---|---|
| Go Lint | `go vet` + `staticcheck` | Vet all 11 modules |
| Go Unit Tests | Go `testing` package | 50+ tests across validator, normaliser, aggregator, store, middleware, handler |
| Integration & E2E | HTTPX (Python test runner) | Starts all Go services; tests full ingestion pipeline, alert lifecycle |
| Frontend Lint | ESLint | Lints `dashboard.js`; checks HTML templates |
| K8s Validation | `kubeconform` + `helm lint` | Validates all manifests and Helm chart |
| Build & Push | Docker Buildx → GHCR | Builds all 10 images; pushes on `main` branch |

CD workflow (`.github/workflows/cd.yml`) triggers after a successful CI run on `main` and runs `helm upgrade --atomic`.

**Required GitHub Secrets:**

| Secret | Used by |
|---|---|
| `GITHUB_TOKEN` | Auto-provided — GHCR push |
| `RABBITMQ_PASSWORD` | CD — Helm install |
| `KUBE_CONFIG` | CD — kubectl context |
| `INGRESS_HOST` | CD — Helm ingress.host |

---

## Testing Instructions

### Go unit tests (no external dependencies)

```bash
# Run all tests across all modules
for mod in shared services/telemetry-ingestion services/log-processing \
           services/metrics-aggregation services/anomaly-detection; do
  echo "=== $mod ==="
  (cd $mod && go test ./... -v -count=1)
done

# Single module
cd services/telemetry-ingestion
go test ./... -v -count=1

# With race detector
go test ./... -race -count=1
```

### HTTPX integration tests (requires running services)

```bash
# Start the platform
docker compose up --build -d

# Wait for health
sleep 30

# Install HTTPX runner (isolated venv recommended)
python -m venv .venv
.venv/bin/pip install httpx pytest pytest-timeout

# Integration tests (pipeline + alert lifecycle)
.venv/bin/pytest tests/integration/ -v

# E2E tests (full workflow including failure simulation)
.venv/bin/pytest tests/e2e/ -v --timeout=120
```

### Fault tolerance scenarios (manual)

```bash
# Scenario 1 — Slow Payment Service (triggers response_time anomaly)
docker compose -f docker-compose.yml -f docker-compose.simulate.yml up -d payment-service
# After 1 min, check: curl http://localhost:8083/api/v1/anomalies?type=high_response_time

# Scenario 2 — Error burst (triggers error_rate anomaly)
curl -X POST http://localhost:9004/simulate \
  -H "Content-Type: application/json" \
  -d '{"scenario":"error_burst","count":60}'
sleep 35
curl "http://localhost:8083/api/v1/alerts?status=open"

# Scenario 3 — Kubernetes pod self-healing
POD=$(kubectl get pods -n observability -l app.kubernetes.io/name=log-processing \
  -o jsonpath='{.items[0].metadata.name}')
kubectl delete pod $POD -n observability
kubectl get pods -n observability -w   # watch recreation

# Scenario 4 — Traffic spike simulation
curl -X POST http://localhost:9004/simulate \
  -d '{"scenario":"high_traffic","count":200}' \
  -H "Content-Type: application/json"
```

---

## Final Demonstration Scenario

```bash
# 1. Start everything
docker compose up --build

# 2. Generate normal traffic — place 10 orders
for i in $(seq 1 10); do
  curl -s -X POST http://localhost:9003/orders \
    -H "Content-Type: application/json" \
    -d '{"user_id":"u-1","product_id":"p-1","quantity":1,"amount":79.99}' > /dev/null
  sleep 1
done

# 3. Open dashboard — http://localhost (or :8085)
# Navigate to: Overview → Logs → Metrics → Traces

# 4. Introduce payment delay
docker compose stop payment-service
docker compose run -d -e SIMULATE_SLOW_DB=true -e HTTP_PORT=9004 payment-service

# 5. Place more orders — response time rises
for i in $(seq 1 5); do
  curl -s -X POST http://localhost:9003/orders \
    -H "Content-Type: application/json" \
    -d '{"user_id":"u-1","product_id":"p-1","quantity":1,"amount":79.99}' > /dev/null
done

# 6. Watch Metrics page — response_time P95 spikes

# 7. Wait 30s — check Alerts page for high_response_time alert

# 8. Inspect error logs on Logs page (service=payment-service level=error)

# 9. Click trace_id on Logs page → Traces waterfall shows slow payment span

# 10. Kubernetes recovery demo
kubectl delete pod -l app.kubernetes.io/name=log-processing -n observability
kubectl get pods -n observability -w
# → Pod disappears, new one starts within ~15s

# 11. GitHub Actions
# Push to main → Actions tab → watch all 6 stages complete
```

---

## Security Implementation

| Concern | Implementation |
|---|---|
| Input validation | Go validator package — every field checked before RabbitMQ publish |
| Rate limiting | Per-IP sliding-window limiter in `shared/middleware` (200 req/s ingest, 300 req/s query) |
| Secure headers | `X-Content-Type-Options`, `X-Frame-Options`, `X-XSS-Protection`, `Content-Security-Policy` |
| CORS | Configurable via `CORS_ALLOWED_ORIGINS` env var; defaults to `*` for development |
| Body size limits | `MaxBodySize(1MB)` on ingest; `MaxBodySize(512KB)` on query services |
| Secrets | Never hardcoded — `.env` for Compose, Kubernetes `Secret` for k8s, `--set` for Helm |
| Database | Parameterised SQL queries throughout; no string concatenation into SQL |
| Container | Non-root user (`appuser`) in all images; no `privileged` containers |

---

## Known Limitations

1. **SQLite single-writer** — `MaxOpenConns(1)` is set on all SQLite connections. Under very high write load the services will queue writes rather than fan out. For production, replace SQLite with PostgreSQL and remove this constraint.

2. **Anomaly detection polling** — The detector polls sibling services every 30 seconds over HTTP rather than consuming from RabbitMQ directly. This means anomaly detection latency is up to 30 seconds plus the evaluation window (5 minutes of data).

3. **In-memory sample app state** — The four e-commerce sample apps (users, products, orders, payments) use in-memory maps. Data is lost on restart. This is intentional — they exist only to generate telemetry.

4. **No authentication on internal APIs** — The platform services do not require authentication tokens. In production, add mTLS between services or an API gateway with auth. The dashboard CORS policy defaults to `*`.

5. **Trace waterfall is log-derived** — Distributed traces are reconstructed from log entries that carry `trace_id`. True span-level waterfall (parent/child spans with precise durations) requires the OTLP pipeline to be fully plumbed to the OTel Collector and a Jaeger-compatible backend.

6. **Vector on Windows** — `docker_logs` source in Vector requires access to `/var/run/docker.sock`. On Docker Desktop for Windows this works via WSL2 but requires the socket mount to be enabled.

7. **Dashboard service not embedded** — Go templates are loaded from the filesystem (`TEMPLATES_DIR`/`STATIC_DIR` env vars). In production, embed them with `//go:embed` for a fully self-contained binary.
