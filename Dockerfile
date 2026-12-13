FROM golang:1.26 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /playstore-api ./cmd/playstore-api


FROM alpine:3.20 AS runtime
RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 app
COPY --from=builder /playstore-api /usr/local/bin/playstore-api

# Koyeb (and most PaaS hosts) route traffic to $PORT. SERVER_PORT, when set,
# still wins (docker-compose sets it to 5003). The Prometheus listener is off
# by default here because a PaaS exposes one port; set METRICS_PORT to enable.
ENV PORT=8000 \
    GIN_MODE=release \
    METRICS_PORT=off
EXPOSE 8000
USER app

ENTRYPOINT ["/usr/local/bin/playstore-api"]
