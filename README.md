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

For an existing installation, keep your current `.env`. Before upgrading a broker created without a fixed hostname, run `docker inspect obs-rabbitmq --format '{{.Config.Hostname}}'` and set `RABBITMQ_HOSTNAME` in `.env` to that value. RabbitMQ uses the node name to find saved queues in its volume. New installations default to `rabbitmq`.

```bash
# 1. Configure secrets on first installation only
cp .env.example .env
# Edit .env — set RABBITMQ_USER, RABBITMQ_PASS

# 2. Start the full stack
docker compose up --build -d --wait

# 3. Access
open http://localhost          # dashboard via Nginx
open http://localhost:3000     # Grafana (admin/admin)
open http://localhost:15672    # RabbitMQ management (obsuser/password)

# 4. Verify health
curl http://localhost/health
curl http://localhost:8085/health
```

On a slow Docker Desktop startup, run `docker compose up -d --wait --wait-timeout 210 rabbitmq` first, followed by `docker compose up -d --wait`. The broker health check waits for the AMQP port to accept connections. Check `docker compose ps -a` and `docker compose logs --tail 50 rabbitmq` if it still fails. Keep the named volumes when troubleshooting.

**Local service links**

| Service | URL |
|---|---|
| Nginx entry point | [Dashboard via Nginx](http://localhost/) |
| Dashboard | [ObsEngine](http://localhost:8085/) |
| Grafana | [Observability Platform dashboard](http://localhost:3000/d/obs-platform-overview/observability-platform) |
| Prometheus | [Queries](http://localhost:9090/graph) · [Scrape targets](http://localhost:9090/targets) |
| RabbitMQ management | [Telemetry queues](http://localhost:15672/#/queues) |
| Loki | [Readiness](http://127.0.0.1:3100/ready) |
| Tempo | [Readiness](http://127.0.0.1:3200/ready) |
| OTel Collector | [Application metrics](http://localhost:8888/metrics) · [Collector metrics](http://127.0.0.1:8889/metrics) · OTLP/gRPC `localhost:4317` · OTLP/HTTP `localhost:4318` |
| Vector | [Health](http://localhost:8686/health) · Ingest `http://localhost:8687` |
| cAdvisor | [Docker host metrics](http://localhost:8086/) |
| Telemetry Ingestion | [Health](http://localhost:8080/health) |
| Log Processing | [Health](http://localhost:8081/health) |
| Metrics Aggregation | [Health](http://localhost:8082/health) |
| Anomaly Detection | [Health](http://localhost:8083/health) |
| Query API | [Service health](http://localhost:8084/api/v1/services/health) |
| ShopEngine | [Shop](http://localhost:9005/shop) |
| User Service | [Users](http://localhost:9001/users) |
| Product Service | [Products](http://localhost:9002/products) |
| Order Service | [Orders](http://localhost:9003/orders) |
| Payment Service | [Payments](http://localhost:9004/payments) |

Place an order in ShopEngine and allow about 30 seconds for export and scraping.
Grafana shows Prometheus charts, Loki logs, and recent Tempo traces. In Grafana Explore,
query Loki with `{service="order-service"}` or search Tempo by the trace ID on the order
receipt. In Prometheus, query `order_created_total` to see completed orders.

RabbitMQ carries logs, metrics, and traces to the platform consumers. Check the publish
and delivery rates on each queue while generating traffic. A queue depth of zero is
normal when consumers keep up. Loki and Tempo retain new telemetry for seven days in
their Docker volumes.

---

## Kubernetes Deployment

### Single-node kind cluster on Docker Desktop

Docker Desktop already has a one-node Kind cluster named `kind-observability`. Use
that context and keep Docker Compose stopped while forwarding ports. Compose and Kind
use the same local ports, and this project needs the available Docker memory for RabbitMQ.

```powershell
docker compose stop
powershell -ExecutionPolicy Bypass -File k8s/local/load-images.ps1
powershell -ExecutionPolicy Bypass -File k8s/local/deploy.ps1
powershell -ExecutionPolicy Bypass -File k8s/local/forward.ps1
```

Rebuild any locally changed `obs/*` image with Docker Compose before running the image
loader. The loader imports local images into Kind's containerd store. The deploy script
renders the overlay and waits for RabbitMQ and every platform deployment. This is
required because the overlay references manifests and configuration files in sibling
project directories.

When updating an existing cluster, restart the deployments whose images you rebuilt
after importing them. For the simulation and telemetry changes, run the following
before starting the port forwards. Existing pods keep their original image even when
a new image has been imported under the same tag.

```powershell
kubectl --context kind-observability -n observability rollout restart deployment/ecommerce-ui deployment/dashboard deployment/telemetry-ingestion deployment/log-processing deployment/metrics-aggregation deployment/anomaly-detection
```

Use ShopEngine at [http://localhost:9005/shop](http://localhost:9005/shop), ObsEngine
at [http://localhost:8085](http://localhost:8085), and Grafana at
[http://localhost:3000](http://localhost:3000). The forwards serve the same
ShopEngine, ObsEngine, Grafana, Prometheus, and RabbitMQ
links in the local service table. They bind to loopback and run until their
`kubectl` processes exit. Restart the forwards after a pod or Windows restart.
The Kind cluster uses separate persistent volumes from Docker Compose. To return to
Compose, stop the hidden port-forward processes and run `docker compose start`.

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

### Shopping in ShopEngine

Open [ShopEngine](http://localhost:9005/shop) after starting the stack. If you already built the previous images, rebuild the storefront, order service and product service together with `docker compose up -d --build ecommerce-ui order-service product-service`.

1. Search for headphones, compare prices, save an item with the heart button and add it to the cart. For footwear or clothing, select a size on the product page.
2. Select a sample shopper or create a profile. Use sample address details at checkout. Payments are simulated and no card details are collected.
3. Place the order and open **Orders**. Each product and size combination gets its own order, payment and trace. Use **View trace** to investigate a request in ObsEngine. Select **All profiles** to include simulation orders.

The product service embeds [32 products](apps/product-service/internal/store/catalog.json) across eight categories. Images ship with the UI. Ratings, review counts and discounts are sample data. **Bestsellers** uses review counts as a proxy for popularity. **Trending** and **Featured** are curated. Device-local cart, wishlist and recent views influence recommendations.

Shopper profiles are shared demo records without authentication. The Go services keep orders, inventory and profiles in memory, so use one replica of each for a consistent demonstration. Restarting a service resets its data. A commercial deployment needs persistent shared storage, authenticated accounts, access controls, payment integration, and idempotent order and inventory recovery.

### Fault simulations in ShopEngine

Open [Simulate](http://localhost:9005/simulate) after starting the updated application. Choose **Run once** or **Run 5 times**. **Stop after this request** cancels the remaining tests. Each fault applies only to the selected test requests. Ordinary checkouts stay independent. No environment flags, restarts or manual API calls are needed. The Test results card also shows a **Live platform status** list: every linked component (ObsEngine, Prometheus, Grafana, RabbitMQ, Tempo, Loki, the OTel collector, Vector, and the order and payment services) is probed through its real API and refreshes every 10 seconds. ObsEngine pages refresh themselves every few seconds, so new logs, metrics, traces and alerts appear without reloading.

- **Normal checkout** places a sample order. Compare it with **Slow database** using the payment or order target. The user and product targets perform standalone lookups.
- **Payment failure** lets you set a decline probability from 0 to 100%. At 100% every test payment is declined.
- **Payment timeout** exceeds the order client's 10-second deadline. **Order error** returns HTTP 500 before the payment step.
- **Error burst** and **High traffic** accept a count of 1 to 200. They submit synthetic telemetry without creating orders.

The results show the downstream response code, duration and a trace link when available. The panel uses the application's HTTP APIs. Keep these demo endpoints private.

### Kubernetes pod recovery

```bash
POD=$(kubectl get pods -n observability -l app.kubernetes.io/name=log-processing \
  -o jsonpath='{.items[0].metadata.name}')
kubectl delete pod $POD -n observability
kubectl get pods -n observability -w   # watch recreation
```

---

## Final Demonstration Scenario

1. Start the stack with `docker compose up --build -d`.
2. Open [Simulate](http://localhost:9005/simulate) and run five normal checkouts.
3. Choose **Slow database**, select **Payment processing** and run five more.
4. Open [Metrics](http://localhost:8085/metrics) and compare payment `response_time` P95 across windows.
5. Inspect [Alerts](http://localhost:8085/alerts) after the next evaluation. Alert creation depends on the measured P95 and deduplication window.
6. Open a checkout trace and compare the payment and product spans in Grafana Tempo.
7. Run a normal checkout again to demonstrate recovery.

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

2. **Anomaly detection polling** — The detector polls sibling services every 5 seconds by default and evaluates the previous 5 minutes of data.

3. **In-memory sample app state** — The four e-commerce sample apps (users, products, orders, payments) use in-memory maps. Data is lost on restart. This is intentional — they exist only to generate telemetry.

4. **No authentication on internal APIs** — The platform services do not require authentication tokens. In production, add mTLS between services or an API gateway with auth. The dashboard CORS policy defaults to `*`.

5. **Trace waterfall is log-derived** — Distributed traces are reconstructed from log entries that carry `trace_id`. True span-level waterfall (parent/child spans with precise durations) requires the OTLP pipeline to be fully plumbed to the OTel Collector and a Jaeger-compatible backend.

6. **Vector on Windows** — `docker_logs` source in Vector requires access to `/var/run/docker.sock`. On Docker Desktop for Windows this works via WSL2 but requires the socket mount to be enabled.

7. **Dashboard service not embedded** — Go templates are loaded from the filesystem (`TEMPLATES_DIR`/`STATIC_DIR` env vars). In production, embed them with `//go:embed` for a fully self-contained binary.
