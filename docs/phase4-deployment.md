# Phase 4 — Docker & Kubernetes Deployment Guide

## Prerequisites

| Tool | Version | Install |
|---|---|---|
| Docker | 24+ | https://docs.docker.com/get-docker/ |
| Docker Compose | v2.20+ | included with Docker Desktop |
| kubectl | 1.29+ | https://kubernetes.io/docs/tasks/tools/ |
| Minikube or Kind | latest | https://minikube.sigs.k8s.io/ or https://kind.sigs.k8s.io/ |
| Helm | 3.14+ | https://helm.sh/docs/intro/install/ |

---

## Part 1 — Docker Compose (Test This First)

### 1.1 Configure secrets

```bash
cp .env.example .env
# Edit .env — set RABBITMQ_USER and RABBITMQ_PASS
```

**Never commit `.env` to source control.** It is already in `.gitignore`.

### 1.2 Start the full stack

```bash
docker compose up --build
```

This builds all 10 images and starts:
- RabbitMQ (5672 AMQP, 15672 management UI)
- OTel Collector (4317 gRPC, 4318 HTTP)
- Vector (8686 API, 8687 HTTP ingest)
- Nginx reverse proxy (port 80)
- 6 platform services (8080–8085)
- 4 sample apps (9001–9004)

### 1.3 Verify

```bash
# All 11 containers should be "Up (healthy)"
docker compose ps

# Access the dashboard through Nginx
open http://localhost

# Direct service checks
curl http://localhost:8080/health   # telemetry-ingestion
curl http://localhost:8085/health   # dashboard
curl http://localhost:9004/health   # payment-service
```

### 1.4 Run the e-commerce workflow

```bash
# Place an order (through Nginx)
curl -X POST http://localhost/ecommerce/orders \
  -H "Content-Type: application/json" \
  -d '{"user_id":"u-1","product_id":"p-1","quantity":2,"amount":159.98}'

# Check telemetry arrived
curl "http://localhost/api/v1/query/logs?limit=20"
```

### 1.5 Teardown

```bash
docker compose down           # keep data
docker compose down -v        # also delete volumes (destructive)
```

---

## Part 2 — Building Images for Kubernetes

Kubernetes pulls images by name, so tag and load them into your local cluster registry:

### Minikube

```bash
# Point your docker CLI at the Minikube daemon
eval $(minikube docker-env)        # Linux/macOS
# PowerShell (Windows): & minikube -p minikube docker-env --shell powershell | Invoke-Expression

# Build all images (repeat for each of the 10)
docker build -f services/telemetry-ingestion/Dockerfile -t obs/telemetry-ingestion:latest .
docker build -f services/log-processing/Dockerfile      -t obs/log-processing:latest .
docker build -f services/metrics-aggregation/Dockerfile -t obs/metrics-aggregation:latest .
docker build -f services/anomaly-detection/Dockerfile  -t obs/anomaly-detection:latest .
docker build -f services/query-api/Dockerfile           -t obs/query-api:latest .
docker build -f services/dashboard/Dockerfile           -t obs/dashboard:latest .
docker build -f apps/user-service/Dockerfile    -t obs/user-service:latest .
docker build -f apps/product-service/Dockerfile -t obs/product-service:latest .
docker build -f apps/order-service/Dockerfile   -t obs/order-service:latest .
docker build -f apps/payment-service/Dockerfile -t obs/payment-service:latest .
```

### Kind

```bash
# Build normally, then load into the cluster
docker build -f services/telemetry-ingestion/Dockerfile -t obs/telemetry-ingestion:latest .
# ... (repeat for all 10)

kind load docker-image obs/telemetry-ingestion:latest
kind load docker-image obs/log-processing:latest
# ... (repeat for all 10)
```

---

## Part 3 — Kubernetes with Raw Manifests

### 3.1 Start a cluster

```bash
# Minikube
minikube start --cpus 4 --memory 6g

# Enable the ingress addon
minikube addons enable ingress
```

### 3.2 Set the RabbitMQ password

```bash
# Encode your password
echo -n "your-password-here" | base64

# Edit k8s/infra/secret.yaml — replace the base64 values
# Then apply
kubectl apply -f k8s/infra/namespace.yaml
kubectl apply -f k8s/infra/configmap.yaml
kubectl apply -f k8s/infra/secret.yaml
kubectl apply -f k8s/infra/rabbitmq.yaml
```

### 3.3 Deploy platform services

```bash
kubectl apply -f k8s/platform/
kubectl apply -f k8s/apps/
kubectl apply -f k8s/ingress/ingress.yaml
```

### 3.4 Verify

```bash
# All pods should become Ready 1/1
kubectl get pods -n observability -w

# Services
kubectl get svc -n observability

# Ingress
kubectl get ingress -n observability
```

### 3.5 Access the dashboard

```bash
# Minikube — get the ingress URL
minikube tunnel &

# Add to /etc/hosts (or C:\Windows\System32\drivers\etc\hosts)
#   <ingress-ip>  observability.local

# Verify
curl http://observability.local/health
open http://observability.local
```

---

## Part 4 — Kubernetes with Helm (Recommended)

### 4.1 Install the chart

```bash
helm install obs ./helm/observability \
  --namespace observability \
  --create-namespace \
  --set rabbitmq.password=my-secure-password \
  --set ingress.host=observability.local
```

### 4.2 Override values

```bash
helm install obs ./helm/observability \
  --namespace observability \
  --create-namespace \
  --set rabbitmq.password=my-secure-password \
  --set global.environment=production \
  --set telemetryIngestion.replicaCount=3 \
  --set hpa.telemetryIngestion.maxReplicas=8 \
  --set ingress.host=obs.example.com \
  --set ingress.tls.enabled=true
```

### 4.3 List / upgrade / rollback

```bash
helm list -n observability

# Rolling update after changing values
helm upgrade obs ./helm/observability \
  --namespace observability \
  --set rabbitmq.password=my-secure-password \
  --set telemetryIngestion.image.tag=v1.1.0

# Rollback if needed
helm rollback obs 1 -n observability

# Uninstall
helm uninstall obs -n observability
```

### 4.4 Validate the chart (no cluster needed)

```bash
# Render templates locally
helm template obs ./helm/observability \
  --namespace observability \
  --set rabbitmq.password=test > /dev/null && echo "Chart renders OK"

# Lint
helm lint ./helm/observability --set rabbitmq.password=test
```

---

## Part 5 — Demonstrating Kubernetes Features

All commands use namespace `observability`.

### 5.1 Pod creation

```bash
kubectl get pods -n observability
# NAME                                  READY   STATUS    RESTARTS
# telemetry-ingestion-7d4f8b6c5-x2k9p   1/1     Running   0
# log-processing-5f7c8d9b8-m3n1q        1/1     Running   0
# ...
```

### 5.2 Service discovery (DNS)

```bash
# From inside a pod, resolve services by DNS
kubectl run dns-test --rm -it --image=busybox -n observability -- \
  nslookup telemetry-ingestion.observability.svc.cluster.local

# Should return the ClusterIP of the telemetry-ingestion service
```

### 5.3 Scaling replicas

```bash
# Manual scale-up
kubectl scale deployment telemetry-ingestion --replicas=4 -n observability
kubectl get pods -n observability -l app.kubernetes.io/name=telemetry-ingestion

# Automatic scaling (HPA)
kubectl get hpa -n observability
# NAME                   REFERENCE                     TARGETS   MINPODS MAXPODS
# telemetry-ingestion-hpa Deployment/telemetry-ingestion 12%/70%   2       6
```

### 5.4 Rolling updates

```bash
# Apply a new image tag
kubectl set image deployment/telemetry-ingestion \
  telemetry-ingestion=obs/telemetry-ingestion:v1.1.0 -n observability

# Watch the rollout
kubectl rollout status deployment/telemetry-ingestion -n observability

# Rollback
kubectl rollout undo deployment/telemetry-ingestion -n observability
```

### 5.5 Self-healing (kill a pod)

```bash
# Get a pod name
POD=$(kubectl get pods -n observability -l app.kubernetes.io/name=telemetry-ingestion -o jsonpath='{.items[0].metadata.name}')

# Kill it
kubectl delete pod $POD -n observability

# Watch Kubernetes recreate it
kubectl get pods -n observability -w
# The deleted pod disappears; a new one starts with a new name
# STATUS goes Pending → ContainerCreating → Running
```

### 5.6 Persistent storage

```bash
kubectl get pvc -n observability
# NAME                       STATUS   VOLUME
# log-processing-data        Bound    pvc-xxx
# metrics-aggregation-data   Bound    pvc-xxx
# anomaly-detection-data     Bound    pvc-xxx

# Data survives pod restarts — delete a pod and the DB is intact
kubectl describe pvc log-processing-data -n observability
```

### 5.7 Resource limits

```bash
kubectl describe deployment log-processing -n observability | grep -A 6 "Resources:"
# Limits:   cpu: 300m, memory: 256Mi
# Requests: cpu: 100m, memory: 64Mi
```

### 5.8 Health probes

```bash
kubectl describe pod -l app.kubernetes.io/name=log-processing -n observability | grep -A 10 "Probes:"
# Liveness:  http-get http://:8081/health
# Readiness: http-get http://:8081/health
```

---

## Part 6 — Networking Summary

| Component | Access | Mechanism |
|---|---|---|
| RabbitMQ | internal only | ClusterIP service; credentials from Secret |
| Platform services | internal only | ClusterIP + FQDN `<svc>.observability.svc.cluster.local` |
| Sample apps | internal only | ClusterIP |
| Dashboard | external | Ingress host `observability.local` |
| Query API | external (read) | Ingress path `/api/v1/query` |
| Telemetry ingest | external (write, rate-limited) | Ingress path `/api/v1/telemetry` |

**Secrets handling:**
- Docker Compose: values come from `.env` (never committed)
- Kubernetes: values come from Secret `obs-secrets` created from base64 — replace before applying
- Helm: passed at install time via `--set rabbitmq.password=...` (never in values.yaml)

---

## Quick Reference

```bash
# Full local stack (Docker Compose)
cp .env.example .env && docker compose up --build

# Minikube + raw manifests
minikube start --cpus 4 --memory 6g
minikube addons enable ingress
# build images into minikube docker-env (see Part 2)
kubectl apply -f k8s/infra/ -f k8s/platform/ -f k8s/apps/ -f k8s/ingress/

# Minikube + Helm
helm install obs ./helm/observability \
  --namespace observability --create-namespace \
  --set rabbitmq.password=change-me
```
