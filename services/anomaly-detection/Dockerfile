FROM golang:1.22-alpine AS builder
WORKDIR /workspace
RUN apk add --no-cache git ca-certificates
COPY go.work go.work
COPY go.work.sum go.work.sum
COPY shared/ shared/
COPY services/ services/
COPY apps/ apps/
WORKDIR /workspace/services/anomaly-detection
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /anomaly-detection ./cmd/

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget \
 && addgroup -S appgroup && adduser -S appuser -G appgroup \
 && mkdir -p /app/data && chown -R appuser:appgroup /app/data
WORKDIR /app
COPY --from=builder /anomaly-detection .
USER appuser
EXPOSE 8083
HEALTHCHECK --interval=15s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://localhost:8083/health || exit 1
ENTRYPOINT ["./anomaly-detection"]
