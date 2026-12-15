FROM golang:1.22-alpine AS builder
WORKDIR /workspace
RUN apk add --no-cache git ca-certificates
COPY go.work go.work.sum ./
# Cache Go module downloads first: only module manifests are copied, so
# source edits do not invalidate the dependency layer (no network needed
# on rebuilds).
COPY shared/go.mod shared/go.sum ./shared/
COPY apps/ecommerce-ui/go.mod ./apps/ecommerce-ui/
COPY apps/order-service/go.mod apps/order-service/go.sum ./apps/order-service/
COPY apps/payment-service/go.mod apps/payment-service/go.sum ./apps/payment-service/
COPY apps/product-service/go.mod apps/product-service/go.sum ./apps/product-service/
COPY apps/user-service/go.mod apps/user-service/go.sum ./apps/user-service/
COPY services/anomaly-detection/go.mod services/anomaly-detection/go.sum ./services/anomaly-detection/
COPY services/dashboard/go.mod ./services/dashboard/
COPY services/log-processing/go.mod services/log-processing/go.sum ./services/log-processing/
COPY services/metrics-aggregation/go.mod services/metrics-aggregation/go.sum ./services/metrics-aggregation/
COPY services/query-api/go.mod ./services/query-api/
COPY services/telemetry-ingestion/go.mod services/telemetry-ingestion/go.sum ./services/telemetry-ingestion/
RUN go mod download
COPY shared/ shared/
COPY services/ services/
COPY apps/ apps/
WORKDIR /workspace/services/metrics-aggregation
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /metrics-aggregation ./cmd/

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget \
 && addgroup -S appgroup && adduser -S appuser -G appgroup \
 && mkdir -p /app/data && chown -R appuser:appgroup /app/data
WORKDIR /app
COPY --from=builder /metrics-aggregation .
USER appuser
EXPOSE 8082
HEALTHCHECK --interval=15s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://localhost:8082/health || exit 1
ENTRYPOINT ["./metrics-aggregation"]
