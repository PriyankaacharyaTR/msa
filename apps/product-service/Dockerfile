FROM golang:1.22-alpine AS builder
WORKDIR /workspace
RUN apk add --no-cache git ca-certificates
COPY go.work go.work
COPY go.work.sum go.work.sum
COPY shared/ shared/
COPY services/ services/
COPY apps/ apps/
WORKDIR /workspace/apps/product-service
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /product-service ./cmd/

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget \
 && addgroup -S appgroup && adduser -S appuser -G appgroup
WORKDIR /app
COPY --from=builder /product-service .
USER appuser
EXPOSE 9002
HEALTHCHECK --interval=15s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://localhost:9002/health || exit 1
ENTRYPOINT ["./product-service"]
