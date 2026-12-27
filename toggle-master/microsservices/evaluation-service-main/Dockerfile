# evaluation-service-main
# =========================================================
# Etapa 1: Build
# =========================================================
FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o evaluation-service .

# =========================================================
# Etapa 2: Runtime
# =========================================================
FROM alpine:3.21

WORKDIR /app

RUN apk upgrade --no-cache && \
    apk add --no-cache ca-certificates && \
    addgroup -g 1000 appuser && \
    adduser -D -u 1000 -G appuser appuser

COPY --from=builder --chown=appuser:appuser /app/evaluation-service .

USER appuser

EXPOSE 8004

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://localhost:8004/health || exit 1

CMD ["./evaluation-service"]