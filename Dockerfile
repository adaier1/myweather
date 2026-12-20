# ---------- Stage 1: build the static Go binary ----------
FROM golang:1.23-alpine AS builder
ARG VERSION=dev
WORKDIR /src

# No third-party Go modules are required; copying go.mod is enough for module mode.
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web

RUN CGO_ENABLED=0 GOOS=linux go build \
      -trimpath \
      -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/weather-bigscreen ./cmd/server

# ---------- Stage 2: minimal runtime with CA certs + tzdata ----------
FROM alpine:3.20
LABEL org.opencontainers.image.title="weather-bigscreen" \
      org.opencontainers.image.description="7-day weather visualization big screen with switchable REST data-source adapters"

RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S app \
 && adduser -S -G app -h /app app \
 && mkdir -p /app/data \
 && chown -R app:app /app

ENV WEATHER_ADDR=:8080 \
    TZ=Asia/Shanghai \
    WEATHER_SETTINGS_FILE=/app/data/settings.json

COPY --from=builder /out/weather-bigscreen /usr/local/bin/weather-bigscreen

USER app
WORKDIR /app
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/v1/health >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/usr/local/bin/weather-bigscreen"]
