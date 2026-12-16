# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/finance-agent ./cmd/finance-agent

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -H -u 10001 appuser && \
    mkdir -p /app/output && chown -R appuser:appuser /app

WORKDIR /app
COPY --from=builder /out/finance-agent /usr/local/bin/finance-agent

USER appuser
EXPOSE 8080

HEALTHCHECK --interval=5s --timeout=3s --retries=12 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1 || exit 1

ENTRYPOINT ["finance-agent"]
CMD ["serve", "--addr", "0.0.0.0:8080"]
