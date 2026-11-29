FROM golang:1.22-alpine AS builder
WORKDIR /workspace
RUN apk add --no-cache git ca-certificates
COPY go.work go.work
COPY go.work.sum go.work.sum
COPY shared/ shared/
COPY services/ services/
COPY apps/ apps/
WORKDIR /workspace/services/dashboard
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /dashboard ./cmd/

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget \
 && addgroup -S appgroup && adduser -S appuser -G appgroup \
 && mkdir -p /app/templates /app/static && chown -R appuser:appgroup /app
WORKDIR /app
COPY --from=builder /dashboard .
COPY services/dashboard/templates/ /app/templates/
COPY services/dashboard/static/    /app/static/
ENV TEMPLATES_DIR=/app/templates
ENV STATIC_DIR=/app/static
USER appuser
EXPOSE 8085
HEALTHCHECK --interval=15s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://localhost:8085/health || exit 1
ENTRYPOINT ["./dashboard"]
