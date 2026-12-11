FROM golang:1.22-alpine AS builder
WORKDIR /workspace
RUN apk add --no-cache git ca-certificates
COPY go.work go.work
COPY go.work.sum go.work.sum
COPY shared/ shared/
COPY services/ services/
COPY apps/ apps/
WORKDIR /workspace/apps/ecommerce-ui
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /ecommerce-ui ./cmd/

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget \
 && addgroup -S appgroup && adduser -S appuser -G appgroup
WORKDIR /app
COPY --from=builder /ecommerce-ui .
COPY apps/ecommerce-ui/templates/ /app/templates/
COPY apps/ecommerce-ui/static/    /app/static/
ENV TEMPLATES_DIR=/app/templates
ENV STATIC_DIR=/app/static
USER appuser
EXPOSE 9090
HEALTHCHECK --interval=15s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://localhost:9090/health || exit 1
ENTRYPOINT ["./ecommerce-ui"]
