# Distributed Observability Platform

**Project report and DevOps implementation guide**

## Abstract

A customer places an order and waits several seconds for confirmation. The store is reachable, its containers are running, and the order eventually succeeds. How can the engineering team identify where the time went? This project uses a small e-commerce system, **ShopEngine**, to produce requests that can be followed across services. A custom Go platform, **ObsEngine**, collects telemetry, processes it through RabbitMQ, stores it in SQLite, calculates latency percentiles and raises alerts. A parallel monitoring stack uses OpenTelemetry, Vector, Prometheus, Loki, Tempo and Grafana to show the same system from application and infrastructure perspectives.

The engineering contribution is the connection between a business action, its runtime evidence and the operational response. A developer can place an order, find the request by trace ID, compare product and payment durations, examine resource use, inject a delay and check whether the alert rules detect it. Docker Compose packages the complete local demonstration. Kubernetes manifests, Kustomize, Helm and GitHub Actions show how the software can be deployed, checked, scaled and released.

**Keywords** — microservices, DevOps, distributed tracing, telemetry, containerization, orchestration, event-driven processing, CI/CD, reliability engineering.

> **Scope of evidence.** This report describes the current repository, including the local Kubernetes overlay. The Compose service list and Kustomize resource counts were checked by rendering the configuration. The local kind API was unreachable during review. Counts describe the intended deployment. Timing examples and experimental outcomes are illustrative unless explicitly identified as configuration values. No runtime performance, availability or test pass rate is claimed.

## Contents

1. [Problem, objectives and scope](#1-problem-objectives-and-scope)
2. [Architecture and technology stack](#2-architecture-and-technology-stack)
3. [ShopEngine and the checkout journey](#3-shopengine-and-the-checkout-journey)
4. [Instrumentation and OpenTelemetry](#4-instrumentation-and-opentelemetry)
5. [Vector and centralized logging](#5-vector-and-centralized-logging)
6. [Ingestion, RabbitMQ and storage](#6-ingestion-rabbitmq-and-storage)
7. [Analytics, anomalies and ObsEngine](#7-analytics-anomalies-and-obsengine)
8. [Prometheus, Grafana, Loki and Tempo](#8-prometheus-grafana-loki-and-tempo)
9. [Docker, containers and networking](#9-docker-containers-and-networking)
10. [Kubernetes nodes, pods and operations](#10-kubernetes-nodes-pods-and-operations)
11. [Delivery automation and testing](#11-delivery-automation-and-testing)
12. [Deployment and verification guide](#12-deployment-and-verification-guide)
13. [Experiments and report evidence](#13-experiments-and-report-evidence)
14. [Troubleshooting and operational risks](#14-troubleshooting-and-operational-risks)
15. [Limitations, future work and conclusion](#15-limitations-future-work-and-conclusion)
16. [DevOps glossary and repository guide](#16-devops-glossary-and-repository-guide)

## 1. Problem, objectives and scope

### 1.1 Problem statement

A single checkout involves several processes. An order may fail because a product is out of stock, the payment service declines the transaction, a network call times out or the order service itself returns an error. Each component sees only part of the request. Inspecting one container's output gives a limited view, particularly when a pod has already been replaced.

**Monitoring** tracks defined conditions such as endpoint availability, CPU consumption and queue depth. **Observability** lets an operator investigate the system's internal behavior using the evidence it emits. In this project a probe can tell us that payment responds to `/health`. A trace can then show that `ProcessPayment` spent 2.5 seconds handling a particular order. Both findings can be true at the same time.

### 1.2 Objectives and acceptance criteria

| Objective | Design choice | Evidence to collect |
|---|---|---|
| Follow a request across services | Propagate a trace context through HTTP calls | One trace ID connecting order, product and payment spans |
| Search events centrally | Normalize structured logs and store them by service and time | A filtered ObsEngine result and a matching Loki entry |
| Measure normal and slow behavior | Store raw metric samples, windowed statistics and Prometheus time series | Baseline and delayed payment latency with units and sample counts |
| Detect operational problems | Run threshold checks and independent Prometheus alert rules | A triggered condition, its measured value and its status history |
| Keep data processing independent of checkout | Use a bounded asynchronous reporter and RabbitMQ consumers | Publish and consume activity, queue depth and eventual query results |
| Reproduce the environment | Version Dockerfiles, Compose, Kubernetes resources and dashboards | Rendered service inventory, pod placement and bound volumes |
| Reduce release risk | Automate checks, image publication and Helm deployment | Workflow logs, image tags and rollout history from an actual run |

### 1.3 DevOps perspective

DevOps connects software delivery with the operation of that software. The feedback cycle here begins when a developer adds an instrumented handler. Tests check the behavior, Docker packages the binary, deployment configuration specifies how it runs and monitoring reveals what changed under traffic. A latency regression can become a repeatable simulation and then a regression test.

The project is a teaching and experimentation environment. Its store uses simulated payments and in-memory business data. The observability services preserve selected operational records independently. This distinction matters when assessing reliability, recovery and the meaning of a successful demonstration.

## 2. Architecture and technology stack

### 2.1 System architecture

The system has three responsibilities. ShopEngine creates business activity. The Go telemetry services turn events into searchable records and alerts. The monitoring tools collect and visualize application and infrastructure signals. The diagram shows the complete Compose configuration. Section 10 explains the Kubernetes differences.

```mermaid
flowchart TB
    B[Browser] --> UI[ShopEngine]
    UI --> U[User service]
    UI --> P[Product service]
    UI --> O[Order service]
    O --> P
    O --> Y[Payment service]
    U & P & O & Y --> R[Shared Go reporter and OTel SDK]
    R -->|JSON events| I[Telemetry ingestion]
    R -->|OTLP over HTTP| C[OpenTelemetry Collector]
    R -->|Structured stdout| V[Vector]
    D[Other container logs] --> V
    V -->|Selected events in Compose| I
    V --> L[Loki]
    C -->|Trace batches| I
    C -->|Traces| T[Tempo]
    I --> Q[RabbitMQ]
    Q -->|Logs and traces| LP[Log processing and logs.db]
    Q -->|Metrics| MA[Metrics aggregation and metrics.db]
    LP & MA --> A[Anomaly detection and anomalies.db]
    LP & MA & A --> API[Query API]
    API --> OBS[ObsEngine dashboard]
    LP & MA & A --> OBS
    PR[Prometheus] -->|Scrape metrics| C
    PR -->|Scrape| X[cAdvisor, Blackbox Exporter and backend metrics]
    G[Grafana] -->|PromQL| PR
    G -->|LogQL| L
    G -->|TraceQL| T
```

*Figure 1. Business requests, telemetry delivery and dashboard queries. Arrows labeled scrape or query point from the reader to the source. Other arrows show requests or event delivery.*

### 2.2 The three signals

| Signal | What it represents | Example from checkout | Where to look |
|---|---|---|---|
| Log | A timestamped record of an event | An order confirmation or a payment failure with an order ID | ObsEngine Logs and Grafana Explore with Loki |
| Metric | A numeric measurement over time | Payment `response_time` in milliseconds or HTTP duration in seconds | ObsEngine Metrics and Grafana with Prometheus |
| Trace | The operations involved in a request, connected by a trace ID | Order creation with child calls to check stock and take payment | Grafana with Tempo for the span tree, ObsEngine for trace-related access logs |

A **span** records one timed operation. A **trace** groups related spans. A **label** identifies a time series or log stream, such as a service name. A trace ID identifies one request and belongs in the event body or trace record. Using a unique trace ID as a metric label would create many distinct series, a problem called high cardinality.

### 2.3 Technologies and responsibilities

Versions below come from the workspace, Dockerfiles and configuration. They identify the repository's choices.

| Layer | Technology | Role in this implementation |
|---|---|---|
| Application code | Go 1.22, `net/http`, `encoding/json`, goroutines and channels | HTTP APIs, middleware, background work and service clients |
| Modular development | [Go workspace](go.work), Go modules | Six platform modules, five application modules and one shared module |
| Frontend | Go HTML templates, CSS, JavaScript, Fetch, EventSource | Server-rendered pages, form actions, filters and live updates |
| Dashboard libraries | Chart.js 4.4.3 and Datastar 0.20.1 loaded by the dashboard layout | Browser charting and reactive UI support |
| Instrumentation | OpenTelemetry Go SDK 1.28.0, OTLP, Protocol Buffers | Trace context, spans, histograms, counters and export |
| Collection | OpenTelemetry Collector Contrib 0.102.0, Vector 0.39.0 | Telemetry routing, batching and log transformation |
| Messaging | RabbitMQ 3.13 with management, AMQP, `amqp091-go` | Durable queues between ingestion and processing |
| Application storage | SQLite via `database/sql` and `modernc.org/sqlite` | Embedded databases owned by individual platform services |
| Monitoring | Prometheus 2.52.0, Blackbox Exporter 0.25.0, cAdvisor 0.49.1 | Scraping, HTTP probing, resource metrics and rule evaluation |
| Investigation | Grafana 11.0.0, Loki 3.5.8, Tempo 2.9.0 | Dashboards, log queries and distributed trace inspection |
| Runtime | Docker, Alpine Linux 3.20, Docker Compose, NGINX 1.27 | Image packaging, local networking, volumes and reverse proxy |
| Orchestration | Kubernetes, kubectl, kind, Kustomize, Helm | Scheduling, service discovery, state reconciliation and releases |
| Delivery | Git, GitHub Actions, Buildx, GitHub Container Registry (GHCR) | Source history, CI jobs, image builds and publication |
| Quality checks | Go test, vet, Staticcheck, Python, pytest, HTTPX, ESLint, kubeconform | Unit, integration, end-to-end, frontend and manifest checks |

The Compose file defines **21 services**. Eleven build Go executables from this repository. Ten use infrastructure images. The 12th Go module, `shared`, is compiled into other binaries and has no separate container.

### 2.4 Two views of a single incident

| Question | ObsEngine | Grafana |
|---|---|---|
| Is the platform healthy? | Query API polls four core backend services | Blackbox probes target six platform and five application endpoints |
| How slow was payment? | Payment business samples, grouped into time windows, including P95 and P99 | HTTP histogram rates over the selected interval, plus individual Tempo spans |
| What failed? | Search normalized logs, anomalies and alert records | Filter Loki streams and open a corresponding Tempo trace |
| Is processing keeping up? | Inspect event freshness and query results | Compare broker publish rate and queue depth with cAdvisor metrics |
| What can an operator change? | Request acknowledgment or resolution of custom alerts (see §7.3) | Explore telemetry and inspect Prometheus rule state |

A dashboard discrepancy can be informative. HTTP middleware includes health requests, while a payment handler emits a business latency sample only on specific paths. The two series can have different counts, units, time ranges and averages.

## 3. ShopEngine and the checkout journey

### 3.1 Application services

| Component | Port | Main interfaces and responsibilities |
|---|---:|---|
| [user-service](apps/user-service/) | 9001 | List and create users at `/users`, fetch `/users/{id}`, validate a user through the separate `/workflow` handler |
| [product-service](apps/product-service/) | 9002 | List products, inspect a product, check `/products/{id}/availability` and handle a separate `/reserve` operation |
| [order-service](apps/order-service/) | 9003 | Accept `POST /orders`, call product and payment, store status, return a trace ID on success, list orders by user |
| [payment-service](apps/payment-service/) | 9004 | Process and list payments at `/payments`, look up a payment, trigger simulations and expose `/simulate/status` |
| [ecommerce-ui](apps/ecommerce-ui/) | 9005 | Serve the catalog, search, product pages, wishlist, cart, checkout, confirmation, profiles, order history and simulations. Proxy browser requests to the business services |

The stores use in-process memory. Seed data includes user `u-1` and product `p-1`, wireless headphones priced at 79.99. Product `p-4` starts with zero stock. Each restart can reset the business state, even if historical logs survive on disk.

The product service embeds a [catalog](apps/product-service/internal/store/catalog.json) with 32 items across eight categories. The UI serves local images and uses JavaScript modules to search, filter and sort the API response. Ratings and review counts are sample data. The bestseller list ranks products by review count. Recommendations combine ratings with categories from the current browser's wishlist, cart and recent views. These browser records are shared across profiles on the device.

The [desktop storefront](docs/shopengine-desktop.jpg) and [mobile storefront](docs/shopengine-mobile.jpg) show the same products and promotions at different screen widths. Both views use the same service endpoints.

### 3.2 Successful order

```mermaid
sequenceDiagram
    actor Buyer
    participant UI as ShopEngine
    participant U as User service
    participant O as Order service
    participant P as Product service
    participant Pay as Payment service
    Buyer->>UI: Browse the shop
    UI->>P: GET /products
    UI->>U: GET /users
    Buyer->>UI: POST /api/order
    UI->>U: GET /users/u-1 to verify the shopper
    UI->>O: POST /orders with user, product, size, quantity, amount and delivery
    O->>P: POST /products/p-1/availability
    P-->>O: Availability, price and sizes
    O->>P: Hold stock using POST /products/p-1/reserve
    P-->>O: Reservation token
    O->>O: Create pending order
    O->>Pay: POST /payments
    alt Payment succeeds
        Pay-->>O: Payment record
        O->>O: Mark confirmed and emit order.created
        O->>P: Commit the reservation
        O-->>UI: HTTP 201 with order, payment and trace_id
        UI-->>Buyer: Display confirmation
    else Payment fails
        Pay-->>O: Decline or call failure
        O->>O: Mark failed and emit order.payment_failed
        O->>P: Release the reservation
        O-->>UI: HTTP 402
        UI-->>Buyer: Display failure
    end
```

*Figure 2. Normal checkout and the payment failure branch. Telemetry export runs separately from the business calls.*

The [UI client](apps/ecommerce-ui/internal/proxy/proxy.go) submits the order directly to the [order handler](apps/order-service/internal/handler/handler.go). The user and product listings help the buyer select inputs. A normal checkout trace begins at the instrumented order service and includes its downstream calls. The separate user workflow is outside this chain.

ShopEngine sends one order per cart line. Each product and size combination has an independent payment and trace. The order service calculates the amount from the product service price. Storefront checkout verifies the submitted total and size, then holds stock under a lock before payment. A stock conflict returns HTTP 409 and prevents payment. Payment failure releases the hold. The UI removes confirmed lines and retains unfinished ones. Delivery addresses are excluded from public order responses.

The simulation panel and legacy requests without delivery details check availability without consuming inventory. Stock holds live in one process. A restart or multiple replicas can disrupt a reservation, and a failed commit or release is only logged. A commercial deployment would require authenticated accounts, durable shared storage, idempotent payment operations, reservation recovery and a real payment provider.

### 3.3 What one request can produce

| Stage | Evidence emitted | How it helps |
|---|---|---|
| HTTP request enters order | Server span and `app.http.request.duration` | Measure total service time and HTTP status |
| Product lookup | Client and server spans, possible `product.stock_miss` | Separate stock rejection from a payment failure |
| Pending order saved | Order creation log and `db.query.duration` | Identify time spent in the simulated store |
| Payment processed | `payment.success` or `payment.failed`, `response_time` and associated logs | Diagnose a slow or declined payment |
| Confirmation | `order.created`, `order.revenue` and a confirmation log | Connect a technical trace with the business outcome |

A successful HTTP response verifies the order path. Telemetry delivery is asynchronous, so a separate check is needed to establish that logs, metrics and traces arrived.

## 4. Instrumentation and OpenTelemetry

### 4.1 What the application records

**Instrumentation** is the code that produces measurements from a running application. The four business backends initialize a shared [OpenTelemetry provider](shared/otel/provider.go), [HTTP middleware](shared/otel/middleware.go) and [reporter](shared/otel/reporter.go). The storefront uses an ordinary HTTP client. The platform's six Go services are monitored separately through their health endpoints, logs and supporting infrastructure.

1. The provider identifies the resource with `service.name`, service version and deployment environment. It also attaches process and operating system information.
2. Middleware extracts the incoming W3C trace context. If there is no parent context, a new trace starts. A server span records the HTTP method, URL, status, response size and duration.
3. The handler can create a child span such as `order-service.CreateOrder`. The traced HTTP client injects the current context into outgoing headers, including `traceparent`. The downstream handler extracts it, preserving the trace ID while creating its own span ID.
4. The request histogram records duration in seconds with HTTP method and status attributes. The middleware marks HTTP 5xx responses as errors. A business handler can mark its own span as failed even when the response is a 4xx, such as a payment decline.
5. The SDK samples every trace. Its batch processor has a five-second timeout and a maximum export batch of 512 spans. The metric reader exports every 15 seconds. These settings trade immediate visibility for fewer network calls.

### 4.2 Direct JSON and OTLP delivery

The reporter places work on a channel with capacity for 256 queued functions. A worker posts JSON with a five-second HTTP timeout. For logs it also writes structured JSON to standard output with `telemetry_origin=reporter`. For metrics it records OpenTelemetry counters when the unit is `count` and histograms for other measurements. A direct trace reporting method is also available.

This design gives the custom platform business events while the OpenTelemetry Protocol (OTLP) carries standardized spans and metrics. When the reporter queue fills, the producer drops work and writes a warning. Its POST helper closes HTTP responses without checking their status codes. Consequently, successful checkout and even a healthy broker cannot guarantee that every event arrives.

### 4.3 Collector pipeline

The [Collector configuration](vector/otel-collector-config.yaml) defines a **receiver**, **processors** and **exporters**. The Collector runs as its own service. Its YAML happens to live beside Vector's configuration.

| Stage | Project configuration | Purpose |
|---|---|---|
| Receive | OTLP/gRPC on 4317 and OTLP/HTTP on 4318 | Applications use HTTP with `OTEL_EXPORTER_OTLP_ENDPOINT=otel-collector:4318` in Compose |
| Limit memory | Check every 5 seconds, 256 MiB limit, 64 MiB spike allowance | Apply pressure to incoming traffic during memory growth |
| Enrich | Insert `platform` and `collector.version` resource attributes | Identify the pipeline that handled the data |
| Batch | Target 512 items, maximum 1,024, timeout 2 seconds | Reduce the number of outgoing requests |
| Export traces | OTLP/gRPC to `tempo:4317` and OTLP/HTTP to ingestion at `/v1/traces` | Preserve complete traces in Tempo and send span summaries to the custom platform |
| Export metrics | Prometheus endpoint on 8888 with resource conversion | Let Prometheus pull application measurements |
| Observe the Collector | Internal metrics on 8889 | Separate Collector health from application measurements |

The exporter named `otlphttp/rabbitmq` posts uncompressed Protobuf to **telemetry-ingestion**. That Go service publishes to RabbitMQ. The exporter has a queue of 1,000 with four consumers and retries configured for up to 300 seconds. The Collector has trace and metric pipelines. Vector and the reporter handle logs.

## 5. Vector and centralized logging

[Vector](vector/vector.yaml) is the project's log collection and transformation agent. Its configuration follows **source → transform → sink**. A source reads events, a transform parses or changes them, and a sink delivers them. Vector Remap Language (VRL) expresses parsing, field conversion, filtering and routing rules.

### 5.1 Docker Compose workflow

1. **Collect.** The Docker source reads container output through the mounted Docker socket. It excludes `obs-vector` and `obs-rabbitmq`. The file source watches `/var/log/apps/*.log`. A producer would need to write to that shared location for the file source to receive anything. The HTTP source accepts JSON on 8687. Port 8686 serves Vector's API.
2. **Normalize.** VRL attempts to parse JSON, reconciles severity fields, derives a service name from the container where needed, attaches the environment and supplies a timestamp. Unrecognized levels fall back to `info`.
3. **Filter.** The Docker and file paths discard debug entries in production. The HTTP path enriches incoming events separately. A route transform classifies events as logs, metrics or traces.
4. **Forward to ingestion.** The HTTP sinks shape payloads for the three `/api/v1/telemetry/` routes. Their batches contain one event each and have retry settings. The log branch excludes reporter-originated records and selected services including ingestion, log processing, metric aggregation and Loki. This reduces duplicates and feedback loops.
5. **Forward to Loki.** The parallel log sink receives the log route before the broker-specific filter. It writes JSON labeled by `service` and `level`. A reporter entry can therefore reach Loki through standard output and ObsEngine through its direct POST.

### 5.2 Kubernetes workflow

The [local Vector configuration](k8s/local/vector.yaml) reads `/var/log/pods/observability_*/*/*.log` through a read-only `hostPath` mount. It excludes its own pod files, parses the Container Runtime Interface (CRI) log prefix, extracts the container name from the path and reads JSON fields such as `level`, `trace_id` and `span_id`. The sink sends these records to Loki.

This configuration has one file source and one Loki sink. The direct reporter and Collector still supply the custom processing path. The Docker socket and HTTP telemetry source on 8687 belong to the Compose setup. Because a node's log directory contains files local to that node, a single Vector pod suits the single-node kind deployment. For a multi-node installation, a DaemonSet could place an agent on each eligible node.

### 5.3 Example log investigation

A payment failure can produce a structured event like the following. The identifiers and timestamp are illustrative.

```json
{
  "service_name": "payment-service",
  "level": "error",
  "message": "payment pay-7 FAILED for order=ord-7 amount=79.99",
  "timestamp": "2026-01-15T10:30:00Z",
  "trace_id": "0123456789abcdef0123456789abcdef",
  "span_id": "0123456789abcdef",
  "metadata": {"order_id": "ord-7", "simulation": "payment_failure"},
  "telemetry_origin": "reporter"
}
```

In Loki, start with the service and level, then search the matching stream for the order ID. In ObsEngine, filter by service or trace ID. In Tempo, open the trace and compare the duration of the payment operation with the order and product operations.

## 6. Ingestion, RabbitMQ and storage

### 6.1 Platform service catalog

| Service | Port | Main role | Dependencies |
|---|---:|---|---|
| [telemetry-ingestion](services/telemetry-ingestion/) | 8080 | Validate events, decode OTLP traces, publish queue messages | RabbitMQ |
| [log-processing](services/log-processing/) | 8081 | Consume logs and trace summaries, categorize and index records | RabbitMQ, `logs.db` |
| [metrics-aggregation](services/metrics-aggregation/) | 8082 | Save raw measurements and calculate time-window statistics | RabbitMQ, `metrics.db` |
| [anomaly-detection](services/anomaly-detection/) | 8083 | Evaluate rules and store anomalies, alerts and threshold records | Log and metric APIs, ingestion health, `anomalies.db` |
| [query-api](services/query-api/) | 8084 | Expose a common query interface and a combined health snapshot | Core platform HTTP APIs |
| [dashboard](services/dashboard/) | 8085 | Render ObsEngine pages and stream updates | Query API plus direct log, metric and anomaly clients |

All eleven Go executables expose `/health`. A service can respond successfully even when a downstream delivery path is failing. Use an end-to-end test event to establish data flow.

### 6.2 Ingestion contracts

| HTTP interface | Request and validation |
|---|---|
| `POST /api/v1/telemetry/logs` | Requires `service_name`, `level` and `message`. Levels are `debug`, `info`, `warning`, `error` and `fatal`. Trace IDs, span IDs and metadata are optional. |
| `POST /api/v1/telemetry/metrics` | Uses `service_name`, `metric_name`, numeric `value`, optional unit, labels and timestamp. The validator checks the names. |
| `POST /api/v1/telemetry/traces` | Requires a trace ID, service, operation, start and end times. Status defaults to `ok` and can be `error`. End must be at or after start. |
| `POST /v1/traces` | Accepts uncompressed `application/x-protobuf` OTLP trace batches. Extracts service, operation, time, status and span identifiers from each span. |

The [validator](services/telemetry-ingestion/internal/validator/validator.go) defaults missing log and metric timestamps to UTC. Valid JSON requests receive **202 Accepted** after the publish call succeeds. Malformed JSON returns 400, validation failures return 422 and a failed JSON publish returns 500. The [OTLP handler](services/telemetry-ingestion/internal/handler/otlp.go) responds with 200 on success, 415 for unsupported encoding or media type and 503 on a publish failure. A batch can be partially published before a failure, which matters when retrying.

### 6.3 RabbitMQ message lifecycle

A **producer** publishes work. A **broker** stores and routes it. A **consumer** retrieves it and acknowledges completion. The [publisher](services/telemetry-ingestion/internal/publisher/publisher.go) wraps each event in a JSON envelope with `type`, `payload` and a UTC `timestamp`. The [AMQP client](shared/rabbitmq/client.go) publishes persistent messages through the default exchange, using the queue name as the routing key.

| Durable queue | Consumer | Successful processing | Dead-letter queue |
|---|---|---|---|
| `logs_queue` | Log processor | Normalize, register the service, insert a log | `dlq.logs` |
| `metrics_queue` | Metric processor | Save the sample and update its aggregate | `dlq.metrics` |
| `traces_queue` | Log processor | Convert each trace event to an access record with operation, status and duration | `dlq.traces` |

- **Durability and persistence** allow queue definitions and persisted messages to survive broker restarts when the broker volume survives.
- **Prefetch** is 10 in the consumer configurations. It bounds the number of unacknowledged deliveries a consumer can hold at once.
- **ACK** confirms successful processing. A handling error triggers **NACK** without requeue. Dead-letter routing sends rejected messages through the direct exchange `dlq.exchange`.
- **Time to live (TTL)** is 86,400,000 milliseconds, or 24 hours, on the main queues. Expired messages can also reach the dead-letter queues.
- **Backpressure** appears when consumers process events more slowly than producers send them. A sustained rise in queue depth, together with older results and a high publish rate, is stronger evidence than a single reading.

The connection helper retries up to five times with increasing delays. The displayed implementation has no end-to-end exactly-once guarantee. Consumers can receive a delivery again after a failure, publishers do not wait for broker confirms and the reporter can drop events before publication. Track both loss and duplicates in reliability testing.

### 6.4 Data model and persistence

| Storage | Runtime tables or format | Ownership and purpose |
|---|---|---|
| `/app/data/logs.db` | `services`, `logs` | Service identity, last seen time, severity, category, message, correlation identifiers, metadata and timestamps |
| `/app/data/metrics.db` | `services`, `metrics`, `aggregated_metrics` | Raw values, units and labels alongside window summaries |
| `/app/data/anomalies.db` | `anomalies`, `alerts`, `thresholds` | Rule violations, observed and threshold values, linked alert records and saved threshold settings |
| Prometheus | Time-series database under `/prometheus` | Scraped numeric series with seven-day retention |
| Loki | Filesystem chunks and TSDB index under `/loki` | JSON log streams with 168-hour retention |
| Tempo | Local write-ahead log and blocks under `/var/tempo` | Trace data with 168-hour block retention |
| Grafana | `/var/lib/grafana` plus mounted provisioning files | UI state, data source configuration and dashboard definitions |

Each Go store supplies its own SQL migration map to the [shared database helper](shared/db/db.go). The helper records applied migrations in `schema_migrations` and uses transactions for pending migrations. Each database handle permits one open connection per process. The separate [SQL files](migrations/) document schemas, including a trace schema. The running log consumer stores trace summaries as access logs. Tempo is the place to inspect the complete parent-child span hierarchy.

The [normalizer](services/log-processing/internal/normalizer/normalizer.go) checks keywords in priority order for security, access and system events, then defaults to application. This method is explainable but can misclassify messages. Trace summaries are explicitly assigned the access category.

## 7. Analytics, anomalies and ObsEngine

### 7.1 Time windows and percentiles

The [metric consumer](services/metrics-aggregation/internal/consumer/consumer.go) stores each raw sample and truncates its timestamp to a fixed window, normally 60 seconds. For a sample at 10:30:42 UTC, the window runs from 10:30:00 inclusive to 10:31:00 exclusive. The consumer reads all samples for the service and metric in that window, computes statistics and inserts or updates the aggregate. An unfinished window can change as more samples arrive. Raw labels are stored, but the aggregation key groups by service, metric and window.

The [statistics code](services/metrics-aggregation/internal/aggregator/aggregator.go) sorts values and calculates count, sum, minimum, maximum, average, P95 and P99. For percentile `p` it chooses the one-based rank `ceil(p × n / 100)`. This is the nearest-rank method.

**Worked example.** Suppose 18 payments take 100 ms each and two take 2,500 ms each. The sum is 6,800 ms, the mean is 340 ms, and both P95 (rank 19) and P99 (rank 20) are 2,500 ms. A mean-only view would hide the delay some customers experienced. With small samples the high percentiles can equal the maximum, so preserve the sample count in the report.

### 7.2 Custom detection rules

The [detector](services/anomaly-detection/internal/detector/detector.go) evaluates rules every 30 seconds by default and queries the last five minutes of data. It suppresses repeated alerts for the same service and anomaly type for 300 seconds. Baselines and suppression timestamps are held in process memory. The rules are deterministic threshold checks with a moving baseline for traffic.

| Anomaly | Default condition | Interpretation |
|---|---|---|
| `high_response_time` | `response_time` P95 > 2,000 ms | A slow tail in at least one returned service window |
| `error_rate` | Error-level logs divided by all logs × 100 > 10% | A platform-wide share of log records. A request may generate several log records. |
| `high_cpu` | Average `cpu_utilization` > 90% | Requires that named metric in the custom metric store |
| `high_memory` | Average `memory_utilization` > 90% | Also requires custom samples |
| `traffic_spike` | Sample count of `request_count` > 3 × prior baseline | Updates the baseline with 70% previous value and 30% current count |
| `service_unavailable` | A request to ingestion, log processing or metric aggregation fails or returns a non-200 status | Creates a critical anomaly for the affected service |

For high response time, the detector assigns low severity above the threshold, medium at 1.5 times the threshold, high at 3 times and critical at 5 times. A P95 of 2,500 ms against 2,000 ms therefore gives **low** severity. The detector writes an anomaly describing the observation and creates a linked alert for operator action.

Three implementation details affect experiments.

- cAdvisor sends CPU and memory measurements to Prometheus. The custom detector reads its own metric API. To exercise its CPU and memory rules, submit samples with the names in the table.
- The synthetic payment burst emits `payment.requests` and `response_time`. The traffic detector looks for `request_count` and counts samples. A burst can increase latency without triggering `traffic_spike`.
- `GET` and `POST /api/v1/thresholds` read and save threshold records. The active detector receives environment-based settings at startup. Updating a stored row alone does not reload those settings.

### 7.3 Query and dashboard interfaces

| Port | Route | Purpose |
|---:|---|---|
| 8081 | `GET /api/v1/logs` | Filter by `service`, `level`, `category`, `search` or `trace_id` |
| 8082 | `GET /api/v1/metrics/raw` and `/api/v1/metrics/aggregations` | Compare inputs with window summaries by service and metric |
| 8083 | `GET /api/v1/anomalies`, `/api/v1/alerts`, `/api/v1/stats` | Filter by type, severity or status where supported and inspect totals |
| 8083 | `PATCH /api/v1/alerts/{id}/status` | Intended alert status update, subject to the routing issue below |
| 8084 | `GET /api/v1/query/logs`, `/metrics`, `/anomalies`, `/alerts` under the same query prefix | One API for multiple data owners |
| 8084 | `GET /api/v1/services/health` and `/api/v1/dashboard` | Probe ingestion, log processing, aggregation and anomaly detection. The snapshot includes recent anomalies and open alerts for the last hour. |
| 8085 | `/overview`, `/services`, `/logs`, `/metrics`, `/traces`, `/alerts` | Render ObsEngine pages with filters, tables and charts |
| 8085 | `GET /api/sse` | Push overview and recent open-alert updates to the browser |

Many list routes support `from` and `to` in RFC 3339 format, with `limit` and `offset` for pagination. The [dashboard client](services/dashboard/internal/api/client.go) uses the query service for health and calls the individual data services for many views. The Traces page requests access-category logs and can filter on `trace_id`.

**Server-Sent Events (SSE)** keep a one-way HTTP stream open. The dashboard sends an initial overview and attempts fresh overview and alert events every ten seconds. The browser subscribes using `EventSource`. Disabling NGINX response buffering helps updates reach the browser promptly.

**Alert lifecycle and current issue.** The intended workflow is `open → acknowledged → resolved`. The storage method records a resolution time for the alert. The [dashboard handler](services/dashboard/internal/handler/handler.go) and [anomaly handler](services/anomaly-detection/internal/handler/handler.go) split paths into nonempty segments. They currently read indexes 3 and 4 respectively, which both select `status` on the documented routes. The numeric IDs are at indexes 2 and 3. The expected symptom is HTTP 400. Verify this separately before reporting a successful lifecycle. Resolving an alert also requires a separate check that the original fault has cleared.

## 8. Prometheus, Grafana, Loki and Tempo

### 8.1 How Prometheus collects metrics

Prometheus periodically requests a metrics endpoint, a process called **scraping**. A **target** is an endpoint being scraped. A **job** groups related targets. Each sample has a timestamp, a numeric value, a metric name and labels. Prometheus stores these time series and evaluates expressions written in PromQL.

The [scrape configuration](monitoring/prometheus/prometheus.yml) sets a 15-second global scrape and evaluation interval, with external labels for the local environment and platform. The named alert rule group overrides its evaluation interval to 30 seconds. Static target names rely on Compose DNS or Kubernetes Services.

| Job | Target or mechanism | Signal |
|---|---|---|
| `prometheus` | `localhost:9090` inside the Prometheus process environment | Prometheus self-monitoring |
| `app-metrics` | `otel-collector:8888` | Business counters and HTTP histograms exported by the Go SDK |
| `otel-collector` | `otel-collector:8889/metrics` | Collector's own activity and errors |
| `rabbitmq` | `rabbitmq:15692/metrics` | Broker metrics |
| `rabbitmq-queues` | `rabbitmq:15692/metrics/per-object` | Queue-level series for the three data queues |
| `loki` and `tempo` | `loki:3100` and `tempo:3200` | Health and internal metrics of the data backends |
| `platform-health` | Blackbox HTTP probes of ports 8080 through 8085 | Reachability of six platform endpoints |
| `apps-health` | Blackbox HTTP probes of ports 9001 through 9005 | Reachability of the four business services and storefront |
| `cadvisor` | `cadvisor:8080/metrics` | Container and root cgroup resource data visible to cAdvisor |

**Blackbox Exporter** makes an external-style HTTP request to the target. Prometheus relabeling passes the original URL as the probe target, preserves that URL as `instance` and directs the scrape to `blackbox-exporter:9115/probe` with the `http_2xx` module. A value of `up=1` for the scrape means Prometheus reached the exporter. A value of `probe_success=0` means the target check failed. Inspect both when diagnosing an outage.

**cAdvisor** reads resource statistics from its runtime environment. Under Docker Desktop or kind, the root cgroup can represent the Linux environment visible inside the virtual machine or node. Avoid describing these values as total Windows hardware usage. A CPU rate multiplied by 100 expresses consumption relative to one CPU core and can exceed 100% across cores.

### 8.2 Grafana provisioning and the ten panels

Grafana queries the backends through [provisioned data sources](monitoring/grafana/provisioning/datasources/prometheus.yaml). Prometheus is the default. Loki has a derived field that extracts a 32-character lowercase hexadecimal `trace_id` from JSON and links it to Tempo. An ID opens useful trace data only when the matching trace was exported and retained.

The [file provider](monitoring/grafana/provisioning/dashboards/dashboards.yaml) checks the dashboard directory every 30 seconds. The [Observability Platform dashboard](monitoring/grafana/dashboards/platform-overview.json) uses a one-hour initial range and a 15-second refresh. Provisioning the JSON in Git lets another deployment recreate the same panels.

| Panel | Interpretation |
|---|---|
| Healthy services | Sum of successful probes across eleven configured HTTP targets. Check for missing series before interpreting the total. |
| Requests by service | Per-second rate of the HTTP histogram observation count over two minutes |
| Average request duration (seconds) | Rate of accumulated duration divided by rate of observations per service |
| Confirmed orders | Sum of `order_created_total` counters. A process restart can reset the counter. |
| RabbitMQ queue depth | Current messages in the log, metric and trace queues |
| RabbitMQ publish rate by queue | Two-minute rate of new messages published per queue |
| Docker host CPU (%) | Root cgroup CPU consumption expressed in core percentages |
| Docker host memory (MiB) | Root cgroup memory in bytes divided by 1,048,576 |
| Application logs | Loki entries from the four business backends |
| Recent checkout traces | Tempo search for the `order-service.CreateOrder` span |

### 8.3 Queries for a live demonstration

**PromQL** can show request rate grouped by service. The histogram count includes instrumented health checks.

```promql
sum by (service_name) (rate(app_http_request_duration_seconds_count[2m]))
```

For mean HTTP latency in seconds, use the same grouping and interval in the numerator and denominator.

```promql
sum by (service_name) (rate(app_http_request_duration_seconds_sum[2m]))
/
sum by (service_name) (rate(app_http_request_duration_seconds_count[2m]))
```

A useful additional query estimates P95 from histogram buckets. This is a bucket-based estimate over five minutes. Compare its units and request population with the custom nearest-rank statistic before drawing conclusions.

```promql
histogram_quantile(
  0.95,
  sum by (le, service_name) (rate(app_http_request_duration_seconds_bucket[5m]))
)
```

**LogQL** can restrict a search to errors from the payment stream and then find an order identifier. Replace the example order ID with one from the experiment.

```logql
{service="payment-service", level="error"} |= "ord-7"
```

**TraceQL** finds checkout operations in Tempo. Open a result and compare the nested durations. The order span includes the time spent waiting for product and payment, so adding all parent and child durations would double-count elapsed time.

```traceql
{ resource.service.name = "order-service" && name = "order-service.CreateOrder" }
```

### 8.4 Prometheus alert rules

The [rule file](monitoring/prometheus/alerts.yml) defines six conditions. The `for` duration requires a condition to persist before the alert fires. A matching condition can appear as pending first.

| Rule | Condition | For | Severity |
|---|---|---:|---|
| `ServiceDown` | A platform probe reports failure | 1 min | Critical |
| `AppServiceDown` | An application probe reports failure | 2 min | High |
| `HighContainerCPU` | Selected `obs-` containers use more than 80% of one CPU over a five-minute rate | 5 min | Warning |
| `HighContainerMemory` | Selected `obs-` containers use over 85% of their reported memory limit | 5 min | Warning |
| `RabbitMQHighQueueDepth` | One monitored queue exceeds 10,000 messages | 2 min | Warning |
| `RabbitMQDown` | Broker metrics scrape reports `up=0` | 1 min | Critical |

The two container rules depend on cAdvisor labels, including the `obs-.*` name pattern. Check the actual series in kind, where names can differ. The memory calculation also needs a meaningful reported limit. A failed broker scrape warrants checking the exporter and network as well as AMQP connectivity. The stack includes Prometheus rule evaluation. Alertmanager and external notification channels are outside this configuration. Custom alerts in SQLite have a separate lifecycle.

## 9. Docker, containers and networking

### 9.1 From a Go module to a running container

An **image** packages a filesystem and instructions for launching a process. A **container** is a running instance with its own process environment, network interfaces and writable layer. Multiple containers can run on the same Docker host. A Dockerfile describes the build, while Compose describes how the containers work together.

The eleven project Dockerfiles use a multi-stage pattern. The [log processor](services/log-processing/Dockerfile) and [storefront](apps/ecommerce-ui/Dockerfile) illustrate the main differences.

1. A `golang:1.22-alpine` builder receives the workspace, dependency metadata, shared packages, services and apps. Build from the repository root so those paths exist.
2. The builder downloads modules and compiles a Linux executable with `CGO_ENABLED=0`. The `-s -w` linker flags omit symbol and debugging information.
3. An `alpine:3.20` runtime stage receives the binary, certificates and health-check support. UI images also receive templates and static assets. Storage services prepare a writable data directory.
4. The runtime switches to `appuser`, declares its port and launches the binary through `ENTRYPOINT`. The compiler stays in the build stage.
5. `EXPOSE` documents the container port. Compose `ports` establishes the host mapping. For example, cAdvisor is reached at host port 8086 while Prometheus uses its internal port 8080.

### 9.2 Compose topology and ports

The [Compose file](docker-compose.yml) places the services on the `obs-net` bridge with subnet `172.28.0.0/16`. Each service can use a stable name such as `rabbitmq` or `payment-service`. Within an ordinary container, `localhost` points to that container. Calling payment from order therefore uses `http://payment-service:9004`. A browser on the host uses `http://localhost:9004`.

| Infrastructure service | Compose access | Use |
|---|---|---|
| `nginx` | `http://localhost` on 80 | Reverse proxy for ObsEngine and selected API routes |
| `rabbitmq` | 5672 for AMQP, `http://localhost:15672` for management, internal 15692 for metrics | Queue delivery, management UI and monitoring |
| `otel-collector` | 4317, 4318, 8888 and loopback 8889 | OTLP input, application metrics and self-metrics |
| `vector` | 8686 and 8687 | Agent API and HTTP event source |
| `prometheus` | `http://localhost:9090` | Queries, targets, rules and alert states |
| `grafana` | `http://localhost:3000` | Dashboards and Explore |
| `loki` | `http://127.0.0.1:3100` | Log backend and readiness endpoint |
| `tempo` | `http://127.0.0.1:3200` | Trace backend and readiness endpoint |
| `blackbox-exporter` | Internal 9115 | HTTP probe execution |
| `cadvisor` | `http://localhost:8086` | Resource metrics and container statistics |

The eleven Go service ports appear in Sections 3 and 6. ShopEngine is at `http://localhost:9005`. ObsEngine is available directly at `http://localhost:8085` or through the Compose proxy.

### 9.3 Startup, resilience and storage

- **Dependencies.** Ingestion, log processing and metric aggregation wait for RabbitMQ health. Anomaly detection waits for the two processing APIs. Query API depends on those APIs and anomaly detection. The dashboard and NGINX come later. Some dependencies only wait for a container to start.
- **Health checks.** Common defaults include a 15-second interval, five-second timeout, 20-second start period and five retries. Only services with configured checks show Docker health status. A green process check cannot establish freshness of all telemetry.
- **Restart policy.** `unless-stopped` restarts an exited container unless it was deliberately stopped. Marking a live process unhealthy alone does not trigger that restart policy.
- **Named volumes.** `rabbitmq_data`, `log_data`, `metrics_data`, `anomaly_data`, `app_logs`, `prometheus_data`, `grafana_data`, `loki_data` and `tempo_data` separate data from disposable container layers. The UI and business stores do not use durable business databases.
- **Bind mounts.** Configuration files and provisioning directories are mounted read-only. Vector and cAdvisor also receive access to host facilities. Treat that access as privileged when deciding where to deploy.
- **Log rotation.** Services using the shared Docker `json-file` configuration rotate at 10 MB and retain up to three files. These local files have a different lifecycle from logs already sent to Loki.

### 9.4 NGINX reverse proxy

The [NGINX configuration](nginx/nginx.conf) uses upstream names and path routing. The root and static assets go to the dashboard. Query, dashboard snapshot and service-health routes use the query API. Telemetry requests go to ingestion with a per-IP rate of 100 requests per second and a burst allowance of 200. The SSE route disables buffering and caching and allows a long read timeout. Access logs include the response status and request timing.

Direct host ports bypass the proxy. For repeatable order experiments use `POST http://localhost:9003/orders` or ShopEngine. Some proxy rewrites preserve a trailing slash or a path prefix that differs from the backend's registered path. In particular, the user handler registers `/workflow` while the proxy passes `/ecommerce/workflow` unchanged.

## 10. Kubernetes nodes, pods and operations

### 10.1 Where the containers run

A **cluster** consists of a control plane and one or more nodes. A **node** is the machine environment that runs pods. In the documented kind setup, Docker runs a Linux container that represents a Kubernetes node. The node's container runtime launches the project containers inside pods. The single node takes both control-plane and workload responsibilities. Another cluster can use separate machines for these roles.

```mermaid
flowchart TB
    H[Developer computer] --> DD[Docker Desktop Linux environment]
    DD --> N[Single kind node]
    N --> CP[Control plane]
    N --> K[Kubelet and container runtime]
    CP -->|Desired pod placement| K
    K --> W[Namespace observability]
    W --> APP[5 ShopEngine pods]
    W --> CORE[6 ObsEngine platform pods]
    W --> MON[8 monitoring and collection pods]
    W --> MQ[1 RabbitMQ StatefulSet pod]
    F[kubectl port-forward] --> S[Services and selected pods]
    S --> APP & CORE & MON & MQ
    CORE --> VOL[Persistent volume claims]
    MON --> VOL
    MQ --> VOL
```

*Figure 3. Intended single-node kind arrangement at steady state. Grouping is logical. System pods, transient rollout pods and supporting Kubernetes resources are omitted.*

A **pod** is the unit Kubernetes schedules. Its containers share a network namespace and can share mounted volumes. The project workload templates each define one main container. A pod can be replaced and receive a new IP address. A Kubernetes **Service** selects ready pods by label and gives callers a stable DNS name and port. One Service can route to several replicas.

### 10.2 How Kubernetes brings up ingestion

1. `kubectl apply` submits desired resources to the API server. The control plane records cluster state in etcd.
2. The Deployment controller creates or updates a ReplicaSet. The ReplicaSet controller creates pods to meet the desired replica count.
3. The scheduler chooses a node based on constraints and available resources. On the local cluster, the single eligible node must have enough capacity.
4. The kubelet asks the runtime to start `obs/telemetry-ingestion:latest`. Configuration comes from `obs-config` and broker credentials from `obs-secrets`.
5. Readiness checks determine when traffic should reach the pod. The `telemetry-ingestion` ClusterIP Service selects matching pods and directs port 8080 to the named HTTP port.
6. Other services can use `telemetry-ingestion:8080` in the same namespace or `telemetry-ingestion.observability.svc.cluster.local:8080` as the full cluster DNS name.
7. If the process repeatedly fails its liveness probe, the kubelet can restart it. If the pod disappears, its controller requests a replacement. A single-node cluster still loses availability when that node is unavailable.

### 10.3 Which deployment includes which tools?

| Capability | Docker Compose | Raw Kubernetes resources | Local Kustomize overlay | Helm chart |
|---|---|---|---|---|
| Six platform services, four business APIs and RabbitMQ | Yes | Yes | Yes | Yes |
| ShopEngine frontend | Yes | Absent | Added | Absent |
| Collector, Vector and monitoring stack | Included | Must be supplied separately | Added | Collector endpoint appears in values and configuration, but the chart lacks the corresponding workload and monitoring templates |
| Browser access | Published ports and NGINX | Optional NGINX Ingress | Loopback port forwards | Configurable Ingress |
| Replication | One named container per service by default | Several two-replica Deployments | One replica per workload | Values and autoscaling templates |
| Autoscaling | None configured | Ingestion HPA | Ingestion HPA removed | HPAs for ingestion, logs and metrics when enabled |
| Persistence | Named Docker volumes | PVCs and broker claim template | Additional PVCs for four monitoring backends | Configurable storage requests |

The [local overlay](k8s/local/kustomization.yaml) builds upon the raw manifests and [additional services](k8s/local/services.yaml). The [Helm chart](helm/observability/) is a separate packaging path. For a demonstration involving both UIs and Grafana, use Compose or the local overlay.

### 10.4 Resource inventory for the local overlay

| Rendered resource | Count | Meaning in this project |
|---|---:|---|
| Namespace | 1 | `observability` groups the project resources |
| Deployment | 19 | Eleven Go workloads plus Collector, Vector, Prometheus, Grafana, Loki, Tempo, Blackbox Exporter and cAdvisor |
| StatefulSet | 1 | RabbitMQ with stable ordinal identity, normally `rabbitmq-0`, and a volume claim template |
| Service | 20 | Cluster-internal addresses for all twenty workloads |
| ConfigMap | 9 | Base configuration plus eight generated configurations for telemetry, monitoring and dashboard provisioning |
| Secret | 1 | Broker password and connection string |
| Explicit PersistentVolumeClaim | 7 | Three SQLite claims and four monitoring claims |

This yields **20 intended application namespace pods** at steady state, assuming each controller reaches its single replica. The StatefulSet creates a further claim for RabbitMQ. That brings the expected total to **eight claims**, with requested sizes of 5 GiB each for logs and metrics, 2 GiB for anomalies, 2 GiB for RabbitMQ and 2 GiB each for Prometheus, Grafana, Loki and Tempo. The sum is **22 GiB of requested storage**. Actual disk use depends on the storage provisioner and written data.

### 10.5 Probes, resources and rolling updates

The [ingestion manifest](k8s/platform/telemetry-ingestion.yaml) provides a concrete example.

| Kubernetes term | Configuration and consequence |
|---|---|
| Request | 100m CPU and 64 MiB memory. The scheduler accounts for one tenth of a CPU core and the requested memory. |
| Limit | 300m CPU and 128 MiB memory. CPU can be throttled and exceeding the memory limit can result in termination. |
| Readiness probe | HTTP `/health` after 5 seconds and every 10 seconds. Repeated failure removes the pod from normal Service traffic. |
| Liveness probe | HTTP `/health` after 10 seconds and every 15 seconds, with a failure threshold of three. Persistent failure can restart the container. |
| Startup probe | The local RabbitMQ patch checks the AMQP port every 5 seconds with 36 attempts, allowing roughly three minutes for startup. |
| RollingUpdate | `maxSurge: 1` and `maxUnavailable: 0` let one extra pod start while preserving the target number of available replicas during a rollout, subject to capacity and readiness. |
| Recreate | The local overlay terminates old SQLite workload pods before replacements start. This avoids overlap at the cost of an interruption. |

A **PersistentVolumeClaim (PVC)** requests storage. A **PersistentVolume (PV)** supplies it, often through a default StorageClass. `ReadWriteOnce` allows read-write mounting by one node and may allow multiple pods on that node. It does not enforce a single SQLite writer. The overlay uses one replica, `Recreate` and `fsGroup: 2000` for the three SQLite services. This reduces concurrent writer and file-permission problems. A volume improves restart persistence. Backups and restore testing address a separate failure case.

### 10.6 Scaling, discovery and access

**Horizontal scaling** increases replica count. **Vertical scaling** gives each replica more resources. A Horizontal Pod Autoscaler (HPA) adjusts replica count using measured load. The raw ingestion HPA targets 70% average CPU utilization relative to the CPU request, between two and six pods. With a 100m request, the target corresponds to about 70m average consumption. A working resource metrics API, commonly supplied by Metrics Server, is needed. The presence of Prometheus alone does not satisfy this dependency.

The [Helm HPA template](helm/observability/templates/platform/hpa.yaml) also defines two-to-four replicas for log and metric processing at 70% CPU. The raw log and metric Deployments each request two replicas sharing a claim. Review storage and concurrency before enabling these settings. Scaling order or payment replicas also requires addressing their independent in-memory stores.

**Ingress** describes external HTTP routing and needs an Ingress controller. The [raw Ingress](k8s/ingress/ingress.yaml) maps `observability.local` to the dashboard, query and telemetry paths. The local overlay omits Ingress and uses [PowerShell port forwarding](k8s/local/forward.ps1). The script checks ports and starts hidden `kubectl` processes bound to `127.0.0.1`. A forward can end when its selected pod is replaced. A port forward tests connectivity through the Kubernetes API and one selected pod. It does not demonstrate load balancing across the Service.

## 11. Delivery automation and testing

### 11.1 Continuous integration

**Continuous integration (CI)** runs checks on proposed or merged changes. The [CI workflow](.github/workflows/ci.yml) runs on pushes to `main`, `develop`, `feature/**` and `fix/**`, and pull requests targeting `main` or `develop`.

```mermaid
flowchart LR
    Git[Push or pull request] --> V[Go vet and Staticcheck]
    Git --> F[Frontend lint]
    Git --> K[kubeconform and Helm checks]
    V --> UT[Unit tests and compilation]
    UT --> IT[HTTPX integration and E2E tests]
    UT & IT & K --> M{Push to main}
    M -->|Yes| Build[Buildx image matrix]
    Build --> Reg[Publish to GHCR]
    Reg --> Passed[Successful CI run on main]
    Passed --> CD[Helm upgrade or install]
    CD --> R[Check selected rollouts]
```

*Figure 4. CI dependencies and the intended release flow. Frontend lint runs separately from the image job's explicit prerequisites.*

| Job | What it checks or produces |
|---|---|
| Go lint | `go vet` across listed modules and Staticcheck on shared and platform code. Staticcheck findings are allowed to continue. |
| Go unit tests | Tests with coverage profiles, then compilation of the listed binaries with CGO disabled |
| Integration and E2E | Starts RabbitMQ, five platform API binaries and four business backends. Python 3.12, HTTPX and pytest exercise the APIs. Shorter evaluation and aggregation intervals speed up the tests. |
| Frontend lint | Node.js 20 runs ESLint for dashboard JavaScript and basic checks for template markers. ESLint is advisory. Node.js is a CI tool here. A Kubernetes node is a machine in the cluster. |
| Kubernetes validation | kubeconform checks the raw directories. Helm 3.14.4 lints and renders the chart with a test password. The local Kustomize overlay needs separate validation. |
| Build and push | On a push to `main`, Buildx builds ten images in a matrix and publishes SHA, branch and default-branch tags to GHCR with GitHub Actions caching. |

The image matrix covers the six platform services and four business backends. `ecommerce-ui` is present in the Go workspace, Compose and local overlay, but absent from the explicit CI image matrix and CD tag list. The HTTP tests do not bring up the full Grafana stack. A successful API test run therefore leaves dashboard provisioning, Loki ingestion and Tempo search to be verified independently.

### 11.2 Continuous delivery and deployment

**Continuous delivery** keeps tested artifacts ready for release. **Continuous deployment** applies successful builds automatically when configured conditions are met. The [CD workflow](.github/workflows/cd.yml) listens for a completed CI workflow on `main` and conditions its deployment job on success. The job targets the GitHub `production` environment, configures Kubernetes access and runs `helm upgrade --install` for release `obs` in namespace `observability`.

- A **chart** contains parameterized Kubernetes templates. A **release** is an installed instance of that chart. [Values](helm/observability/values.yaml) hold repository names, tags, resources, thresholds, service ports, Ingress settings and autoscaling parameters.
- `--atomic` and a five-minute timeout request cleanup of a failed install or rollback of a failed upgrade. Database data and external side effects need their own recovery plans.
- The workflow explicitly checks rollout status for ingestion, log processing and dashboard. Cluster access, a broker password and the Ingress host are supplied through `KUBE_CONFIG`, `RABBITMQ_PASSWORD` and `INGRESS_HOST`. Image publication uses the GitHub token.
- Before using this path for a release, compare the rendered image references with the registry. CI publishes under `ghcr.io/<owner>/obs/<service>`. CD supplies a registry prefix already ending in `/obs` while the [Helm image helper](helm/observability/templates/_helpers.tpl) appends repositories beginning with `obs/`. This can create a repeated `/obs/obs/` path.
- The deploy job computes its short tag from the checkout. Tie deployment to the triggering run's exact commit or published image digest to avoid a mismatch when new commits arrive. Also check namespace ownership because the chart includes a Namespace resource and the deploy command requests namespace creation.

### 11.3 Test strategy

| Test level | Repository evidence | What a passing test establishes |
|---|---|---|
| Unit | Go `*_test.go` files for shared middleware, validators, normalizer, aggregator and storage | Individual functions and persistence methods behave as asserted |
| Handler and fault tests | [Ingestion tests](services/telemetry-ingestion/internal/handler/fault_tolerance_test.go) with an HTTP test server and failing publisher | Defined HTTP behavior under selected broker and input failures |
| Integration | [Pipeline suite](tests/integration/test_pipeline.py) | Requests cross API, broker, consumer and storage boundaries. Includes queries, percentiles and alert operations. |
| End-to-end | [Workflow suite](tests/e2e/test_full_workflow.py) | Application requests produce observable effects across running services |
| Deployment smoke test | Render manifests, inspect readiness and run the trace-ID demonstration in Section 12 | An installed environment can process a specific business request |

Some Python tests skip when services cannot be reached. Report pass, fail and skip counts separately. For a tracing claim, inspect a real parent-child span tree in addition to checking that an ID appears in logs. The alert status path issue in Section 7 is relevant to the lifecycle tests.

## 12. Deployment and verification guide

The following PowerShell examples start in the repository root. Use a local demonstration environment with sample data. Choose Compose or kind for the main run because both use many of the same host ports.

### 12.1 Start the full stack with Docker Compose

Use Docker Desktop with Linux containers and the Docker Compose plugin, or an equivalent Docker environment. Building all services through Docker does not require a separate host Go installation.

```powershell
if (-not (Test-Path -LiteralPath .env)) {
    Copy-Item -LiteralPath .env.example -Destination .env
}
docker compose config --services
```

Review the local `.env` before startup. Keep `RABBITMQ_USER`, `RABBITMQ_PASS` and the credentials inside `RABBITMQ_DSN` consistent. Use broker hostname `rabbitmq` inside Compose. Set `GRAFANA_PASSWORD` for the local Grafana instance. Keep real credentials out of Git and screenshots.

```powershell
docker compose up --build -d
docker compose ps
Invoke-RestMethod http://localhost:8084/api/v1/services/health
Invoke-RestMethod http://localhost:9090/-/ready
Invoke-RestMethod http://localhost:3000/api/health
```

Check the UI at [ShopEngine](http://localhost:9005/shop), [ObsEngine](http://localhost:8085/overview), [Grafana](http://localhost:3000), [Prometheus Targets](http://localhost:9090/targets) and [RabbitMQ management](http://localhost:15672). Wait for readiness before generating traffic. `docker compose stop` stops the project containers while keeping their volumes. Recreating a container can reset its in-memory shop records.

### 12.2 Run the same demonstration with kind

Use Docker, kind and kubectl. The local overlay uses files outside `k8s/local`, so the render command below relaxes Kustomize's file-loading restriction for this trusted checkout. Inspect the local Secret configuration before applying it. The broker password and AMQP connection string must agree with the configured broker user. Keep real credentials out of tracked YAML.

```powershell
docker compose build
kind get clusters
# Create this cluster only when it does not already exist.
if ('observability' -notin @(kind get clusters)) {
    kind create cluster --name observability
}
$images = @(docker compose config --images | Where-Object { $_ -like 'obs/*' })
kind load docker-image --name observability @images
kubectl --context kind-observability get nodes -o wide
kubectl kustomize k8s/local --load-restrictor LoadRestrictionsNone |
    kubectl --context kind-observability apply -f -
kubectl --context kind-observability -n observability rollout status statefulset/rabbitmq --timeout=5m
kubectl --context kind-observability -n observability wait --for=condition=Available deployment --all --timeout=5m
kubectl --context kind-observability -n observability get pods -o wide
kubectl --context kind-observability -n observability get services,pvc
```

The `obs/*` images are built locally and loaded into the node because the local workloads use `IfNotPresent`. Infrastructure images must also be available to the node. A previously cached `latest` tag can obscure changes, so inspect the image ID when verifying a rebuild. For reproducible deployments use a unique version or digest.

If this project's Compose stack still owns the ports, stop it before forwarding. The script returns process IDs for the background forwards.

```powershell
docker compose stop
$forwards = & .\k8s\local\forward.ps1 -Context kind-observability
$forwards | Format-Table
Invoke-RestMethod http://127.0.0.1:8084/api/v1/services/health
```

Use ports 9005 and 8085 directly. The overlay and Compose have separate storage. To verify node placement, look at the `NODE` column in `get pods -o wide`. To establish storage persistence, record the claim names and compare historical log IDs before and after a planned processor restart.

### 12.3 Validate the alternative Helm package

These commands check the chart without installing it. The example password is a placeholder for rendering. Display only the image lines because a complete template render can contain Secret data.

```powershell
helm lint helm/observability --set rabbitmq.password=render-only
helm template obs helm/observability --namespace observability --set rabbitmq.password=render-only |
    Select-String 'image:'
```

For a shared cluster, review the generated paths, storage classes, controller availability, namespace ownership and credential management first. Inspect an existing release with `helm history obs -n observability`. Helm rollback selects a previous release revision, while `kubectl rollout history` describes revisions of a specific controller.

### 12.4 Trace a real checkout

With either local deployment ready, use the browser or run the request below. The API method captures the exact trace ID for follow-up queries. Leave the same PowerShell session open for the experiments.

```powershell
$orderBody = @{
    user_id = 'u-1'
    product_id = 'p-1'
    quantity = 1
    amount = 79.99
} | ConvertTo-Json
$order = Invoke-RestMethod -Method Post -Uri 'http://localhost:9003/orders' -ContentType 'application/json' -Body $orderBody
$order | ConvertTo-Json -Depth 5
$traceId = $order.trace_id
if (-not $traceId) { throw 'Checkout did not return a trace ID.' }
$logsUrl = "http://localhost:8081/api/v1/logs?trace_id=$traceId"
$logs = Invoke-RestMethod $logsUrl
$logs.data | Select-Object timestamp,service_name,level,message
```

If the first log query is empty, repeat it after the consumers and Collector have had time to process the request. In ObsEngine, use the trace ID in Logs and Traces. In Grafana Explore, select Tempo and search by the same ID. Expand the product and payment branches. Compare their durations with the total order duration. Query the payment aggregate independently.

```powershell
$metricUrl = 'http://localhost:8082/api/v1/metrics/aggregations?service=payment-service&metric=response_time'
(Invoke-RestMethod $metricUrl).data |
    Select-Object window_start,window_end,count,avg,p95,p99
Invoke-RestMethod 'http://localhost:8084/api/v1/dashboard'
```

### 12.5 Run source-level and HTTP tests

For local Go checks, use the workspace module list so that each module is visited, including the storefront. Use a Go toolchain compatible with the workspace. For HTTP tests, keep the APIs running and use the pinned [Python requirements](tests/requirements.txt).

```powershell
$modules = (go work edit -json | ConvertFrom-Json).Use.DiskPath
foreach ($module in $modules) {
    Push-Location -LiteralPath $module
    try {
        go test ./... -count=1
        if ($LASTEXITCODE -ne 0) { throw "Tests failed in $module" }
    } finally {
        Pop-Location
    }
}
```

```powershell
if (-not (Test-Path -LiteralPath .\.venv\Scripts\python.exe)) {
    python -m venv .venv
}
.\.venv\Scripts\python.exe -m pip install -r tests/requirements.txt
.\.venv\Scripts\python.exe -m pytest tests/integration -v --timeout=60
.\.venv\Scripts\python.exe -m pytest tests/e2e -v --timeout=120
```

Run experiments separately from automated tests. Both can create events that affect the five-minute detection window. CI uses shorter windows and lower alert thresholds than the local defaults, so record the environment with each result.

## 13. Experiments and report evidence

### 13.1 Proposed methodology

1. Record the commit, local changes, deployment mode, date, time zone, image versions, node resources and monitoring interval. Use a consistent UTC time range across tools.
2. Confirm target health and select Normal checkout. Place a fixed number of normal orders with the same item and quantity. Record successes, observed latency and sample counts.
3. Change one variable. Repeat the same workload and capture an example trace, corresponding logs, metric windows and alert state.
4. Select Normal checkout again. Verify a fresh healthy transaction and allow the previous five-minute window to age out. Account for deduplication when repeating a test.
5. Compare the measurements against the acceptance criteria in Section 1. Preserve failures and skipped checks as findings.

### 13.2 Slow payment experiment

1. Open [ShopEngine Simulate](http://localhost:9005/simulate) and choose **Normal checkout**. Select **Run 5 times** and record the results.
2. Select **Slow database** and **Payment processing**. Run the same five requests in a new measurement window. The panel shows the response code, elapsed time and a trace link when available.
3. Select **Stop after this request** to skip the remaining requests in a batch. Only these test requests carry the fault. Regular checkouts stay independent and the next baseline needs no restart.

The [simulator](apps/payment-service/internal/simulation/simulation.go) adds 2,500 ms to payment processing. Inspect the returned traces in Tempo and use `$metricUrl` to check the P95 for the corresponding window. When P95 exceeds 2,000 ms, check for `high_response_time` after a detector evaluation. Existing samples, prior alerts or a missed telemetry delivery can affect the result.

```powershell
(Invoke-RestMethod $metricUrl).data | Select-Object window_start,count,avg,p95,p99
Invoke-RestMethod 'http://localhost:8083/api/v1/anomalies?service=payment-service&type=high_response_time'
Invoke-RestMethod 'http://localhost:8083/api/v1/alerts?status=open'
```

### 13.3 Other controlled scenarios

| Scenario | Local stimulus | Evidence to look for |
|---|---|---|
| Out of stock | Submit an order for `p-4` | HTTP 409, a stock warning and no payment branch for this attempt |
| Payment decline | Choose Payment failure at 100% | HTTP 402, a failed order and correlated payment and order error records |
| Timeout | Choose Payment timeout | A 15-second simulated delay can exceed the order client's 10-second timeout. Check the caller and callee timelines. |
| Immediate order failure | Choose Order error | HTTP 500 and `order.error.simulated` before downstream calls |
| Error burst | Select Trigger error burst | Synthetic error logs and `payment.errors`. The platform-wide error share must exceed the threshold for an alert. |
| Synthetic traffic | Select Trigger high traffic | Synthetic logs and metric samples. |
| Infrastructure recovery | During a planned local rollout of a stateless component, watch pod names, readiness and probe status | Record how long the new pod takes to become ready. Distinguish a planned rollout from crash recovery. |

Both burst controls accept 1 to 200 events and schedule background generation. Synthetic telemetry does not represent completed purchases. The [ShopEngine proxy](apps/ecommerce-ui/internal/proxy/simulation.go) sends a separate request for each test. Checkout faults travel in request headers and the order service forwards payment faults to the payment service. Slow user and product tests target their respective lookup APIs directly. No service-wide simulation setting is stored.

### 13.4 Results worksheet

Fill this table from actual runs. Use the same number of requests and comparable windows for baseline and delay measurements. Record any dropped or missing samples.

| Observation | Baseline | Injected fault | After recovery |
|---|---|---|---|
| Start and end time in UTC | — | — | — |
| Orders attempted, confirmed and failed | — | — | — |
| Payment sample count and mean in ms | — | — | — |
| Payment P95 and P99 in ms | — | — | — |
| Example trace ID and longest downstream span | — | — | — |
| Successful probes out of 11 and missing targets | — | — | — |
| Peak queue depth and time to drain | — | — | — |
| Error logs divided by total logs | — | — | — |
| First anomaly time, severity and alert status | — | — | — |

**Suggested report figures.** Capture the order confirmation with its trace ID, the same request in Tempo, the related Loki or ObsEngine records, a before-and-after latency chart, the RabbitMQ queue view, the Prometheus targets and the Kubernetes node, pod and PVC listings. For a deployment chapter, add a CI run and rollout status if available. Give each figure a timestamp, query or command and a sentence explaining what it establishes. Redact credentials, personal details and connection strings.

## 14. Troubleshooting and operational risks

### 14.1 Diagnose by following the data

Start with one known order and a narrow time range. Check the business response, the producer, the transport, the storage layer and finally the dashboard. This sequence helps locate the first point where expected evidence disappears.

| Symptom | Checks and interpretation |
|---|---|
| A container is running but checkout fails | Call the order API directly, inspect its HTTP status and compare product and payment logs. A simple health check can succeed during a business failure. |
| Ingestion exits during startup | Inspect RabbitMQ health, the broker hostname and credential consistency. An existing broker volume may retain earlier credentials. |
| HTTP 202 but no searchable record | Check the matching queue, consumer count, dead-letter queue, processor logs and database mount. Also check time filters and UTC conversion. |
| Empty application metrics in Grafana | Generate traffic, allow SDK export and Prometheus scrapes, then inspect `app-metrics` at Targets. Check the metric name and labels in Prometheus before editing the panel. |
| Queue panels show no data | Check the `rabbitmq` and `rabbitmq-queues` targets and availability of the broker's Prometheus endpoint on 15692. Missing series and a measured zero have different meanings. |
| Logs appear in ObsEngine only | Check Vector input access, the selected runtime configuration, Loki readiness, labels and time range. Direct reporter delivery can continue independently. |
| Checkout logs exist but the trace is missing | Inspect Collector connectivity, receiver port 4318, Tempo export and the time range. A custom JSON trace POST alone goes through the broker and does not populate Tempo. |
| Alerts do not appear | Check the exact metric name, units, sample count, five-minute lookback, evaluation interval and duplicate suppression. Verify whether the condition belongs to Prometheus or ObsEngine. |
| Alert update returns 400 | Inspect the ID extraction discussed in Section 7. Treat the failed operation as a test result. |
| Pod is `Pending` | Review events, available CPU and memory, claim binding and StorageClass. |
| `ImagePullBackOff` or stale binary | Check the rendered repository path, tag, registry access and images loaded into the kind node. |
| `CrashLoopBackOff` | Inspect the previous container's logs, startup dependencies, probe configuration, writable paths and termination reason. |
| Local browser cannot connect after a rollout | Check the selected context, service endpoints and port-forward processes. A replacement pod may need a new forward. |

Useful inspection commands follow. The first pair targets Compose. The others target the local kind cluster explicitly.

```powershell
docker compose ps
docker compose logs --tail 50 telemetry-ingestion log-processing metrics-aggregation
kubectl --context kind-observability -n observability get pods -o wide
kubectl --context kind-observability -n observability get events --sort-by=.metadata.creationTimestamp
kubectl --context kind-observability -n observability describe deployment telemetry-ingestion
kubectl --context kind-observability -n observability get endpointslices
kubectl --context kind-observability -n observability logs deployment/otel-collector --tail=50
kubectl --context kind-observability -n observability get pvc
```

### 14.2 Security and configuration review

The project includes several controls that can be inspected in the code. The [shared middleware](shared/middleware/security.go) provides HTTP response headers, Cross-Origin Resource Sharing (CORS), a body-size wrapper and per-IP rate limiting. Ingestion uses a 1 MiB request limit and a 200-request one-second rate window. Query API uses 300 requests per one-second window. These in-process counters are local to each replica. NGINX adds a separate limit on the proxied telemetry path.

All eleven project Dockerfiles run their final programs as a non-root user. Multiple local monitoring workloads disable automatic service account token mounting. Local port forwards bind to loopback. The following concerns remain important when moving beyond a personal demonstration.

- The custom APIs lack a comprehensive authentication and authorization layer. Restrict ingestion, simulations, dashboard access and alert changes to authorized users. CORS controls browser behavior and does not authenticate callers.
- Local OTLP traffic uses insecure transport, Loki has authentication disabled and multiple Compose ports are published without a loopback restriction. Use a private environment for the demo. Review network policies, encrypted transport and access controls before broader exposure.
- Base64-encoded Secret fields are reversible. Use an appropriate secret manager or deployment-time injection for shared environments, restrict access to Secrets and rotate demonstration credentials.
- Vector's Docker socket and cAdvisor's host mounts expose sensitive host resources. Review the minimum access each agent needs. Keep sensitive field values, user emails and credentials out of exported logs.
- The public dashboard libraries are loaded from a CDN. Check browser connectivity before an offline demonstration or package the dependencies locally.

### 14.3 Reliability measures for evaluation

**Site reliability engineering (SRE)** uses measurable indicators to understand how well a service meets user expectations. A service-level indicator (SLI) is a measurement. A service-level objective (SLO) is the target for that measurement over a stated period. A service-level agreement (SLA) is a commitment to a consumer. The repository defines operational thresholds and supplies data from which objectives could be evaluated.

| Candidate indicator | How to measure it | Interpretation caution |
|---|---|---|
| Checkout success | Confirmed orders divided by eligible checkout attempts | Define how expected out-of-stock responses and deliberate declines are counted |
| HTTP availability | Successful probe observations divided by scheduled observations | Record missing probes and gaps in the monitoring system |
| Latency | P95 payment duration and full checkout duration in comparable windows | Payment time is only part of checkout time |
| Telemetry completeness | Unique test event IDs found after a fixed wait divided by unique IDs sent | Count duplicates separately and allow time for asynchronous processing |
| Detection delay | First matching anomaly time minus fault start time | Collection, aggregation and evaluation have different schedules |
| Recovery time | First sustained successful check after restoration minus fault start time | A manually resolved alert alone gives insufficient evidence of recovery |

The four common monitoring signals are **latency**, **traffic**, **errors** and **saturation**. The project exposes these through duration metrics, request rates, error records and resource or queue pressure. Queue depth is especially useful because checkout can continue while operational data falls behind.

## 15. Limitations, future work and conclusion

### 15.1 Design trade-offs and priorities

| Priority | Current constraint | Proposed improvement and verification |
|---|---|---|
| 1. Correctness | Alert update path parsing and saved threshold rules can differ from operator expectations | Correct segment parsing, define when saved thresholds take effect and add handler tests that verify persisted changes through the API |
| 2. Deployment consistency | The chart and workflows omit some local components and can construct an incorrect registry path | Publish the storefront image, align registry naming, render every deployment mode in CI and verify data sources after a clean install |
| 3. Delivery reliability | Bounded reporting, partial batch failures and missing publisher confirmations allow loss or duplicates | Add event IDs, publish confirmation, bounded retry, idempotent processing, dropped-event counters and a tested dead-letter replay procedure |
| 4. Storage and scale | In-memory business stores reset, SQLite writers share local files and a single broker is a failure point | Introduce durable business storage, evaluate a shared database for multiple writers and test backup, restoration and broker recovery |
| 5. Multi-node coverage | One Vector and one cAdvisor Deployment see node-local resources | Evaluate per-node collection, cluster-aware target discovery and label selectors using a multi-node test |
| 6. Alert quality | Custom CPU, memory and traffic rules need matching inputs. No external alert delivery is configured. | Align metric contracts, add tests for each detector, define team-owned SLOs and integrate notification routing |
| 7. Capacity and cost | All traces are sampled, metric windows are recomputed per event and the SQLite stores lack an explicit history cleanup job | Measure throughput, processing delay and disk growth, then evaluate sampling, incremental aggregation and retention policies |

### 15.2 Conclusion

The project demonstrates how an order can be used to investigate a distributed system. The trace connects operations, the logs describe individual outcomes and the metrics show whether a problem affects a wider population. RabbitMQ separates telemetry intake from processing. The custom Go platform makes validation, aggregation and alert creation inspectable, while Grafana combines application measurements with infrastructure evidence.

The strongest demonstration is a checkout that still succeeds during a controlled payment delay. Compare the healthy endpoint probes, the slow payment span, the change in P95 and the resulting anomaly. Then restore normal behavior and verify a new transaction. This connects DevOps practices from reproducible deployment and controlled testing to diagnosis and recovery. The conclusions of a final experimental report should reflect the measured data in Section 13.

## 16. DevOps glossary and repository guide

### 16.1 Terminology in context

| Term | Meaning and project example |
|---|---|
| Microservice | An independently running component with a defined interface, such as order processing |
| API contract | The agreed request fields, response format and status codes between callers and a service |
| Synchronous call | A caller waits for a result, as order does when checking availability |
| Asynchronous processing | Work proceeds independently after submission, as RabbitMQ consumers do after ingestion |
| Eventual consistency | A newly accepted event may take time to appear in a query |
| Correlation ID | A shared identifier used to group related evidence. The trace ID connects operations and logs here. |
| Counter, gauge, histogram | A cumulative event count, a value that can rise or fall, and a distribution of observations. Confirmed orders, queue depth and request durations illustrate them. |
| Exporter | A component that exposes or forwards measurements. Blackbox Exporter exposes probe results, while the SDK exports OTLP. |
| Artifact, tag, digest | A build output, a human-readable reference to an image and a content identifier for a particular image |
| Registry | A repository service for distributing container images, such as GHCR |
| Infrastructure as code | Describing infrastructure in versioned files so a deployment can be reviewed and repeated |
| Configuration as code | Tracking rules, thresholds, scrape jobs and Grafana dashboard definitions alongside source |
| Orchestration | Maintaining workloads, networking and storage across nodes through Kubernetes controllers |
| Desired state and reconciliation | The manifest specifies the target state. Controllers work to bring observed state back to the target. |
| ReplicaSet | A controller that maintains a requested number of matching pods for a Deployment |
| StatefulSet | A controller with stable pod identities and per-replica storage support, used here for RabbitMQ |
| DaemonSet | A controller that can run one pod on each eligible node, useful for future node-wide log collection |
| ClusterIP and DNS | Internal Service address and name resolution for connections such as `payment-service:9004` |
| ConfigMap and Secret | Kubernetes objects for regular configuration and sensitive values respectively |
| Kustomize overlay | A set of patches and additional resources applied to base manifests for a particular environment |
| Helm values | Inputs to templates that control release-specific settings such as image tags and replica bounds |
| Rollout and rollback | Gradually applying a new workload revision and returning to a previous revision when needed |
| Smoke test | A small check that a deployment works, such as a checkout followed by trace lookup |
| Fault injection | Deliberately introducing a controlled failure or delay to study detection and recovery |
| Idempotency | Repeating an operation with the same identity has the same effect as completing it once. This is a future requirement for reliable replay. |
| MTTD and MTTR | Mean time to detect and mean time to recover across incidents. A single experiment supplies one observation for each measure. |

### 16.2 Source map for report preparation

| Source | Use in the report |
|---|---|
| [README](README.md), [testing notes](docs/phase2-testing.md), [deployment notes](docs/phase4-deployment.md) | Project background and earlier procedures. Check older counts and commands against the current manifests. |
| [Applications](apps/), [platform services](services/), [shared libraries](shared/) | Implementation, handler logic, data models and instrumentation |
| [Environment template](.env.example), [Compose](docker-compose.yml), [simulation panel](apps/ecommerce-ui/templates/simulate.html) | Reproduction settings, default threshold values, runtime images and fault controls |
| [Vector and Collector](vector/), [NGINX](nginx/nginx.conf) | Collection, routing and reverse proxy behavior |
| [Prometheus](monitoring/prometheus/), [Grafana](monitoring/grafana/), [Loki](monitoring/loki/loki.yaml), [Tempo](monitoring/tempo/tempo.yaml) | Monitoring methods, queries, dashboard panels and retention |
| [Infrastructure](k8s/infra/), [platform workloads](k8s/platform/), [business workloads](k8s/apps/), [local overlay](k8s/local/) | Node and pod design, probes, persistence, networking and deployment differences |
| [Helm package](helm/observability/), [workflows](.github/workflows/), [tests](tests/) | Delivery automation, validation scope and reproducibility |

For a submitted report, record the exact source revision, identify any local changes included in the demonstration and attach the measurements used for each conclusion. The diagrams above are written in Mermaid and can be rendered by a compatible Markdown preview for inclusion as figures.
