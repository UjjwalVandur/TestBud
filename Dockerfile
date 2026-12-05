# ── Stage 1: Build ──────────────────────────────────────────────
FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /api  ./cmd/api \
 && CGO_ENABLED=0 go build -o /seed ./cmd/seed

# ── Stage 2: Runtime ────────────────────────────────────────────
FROM alpine:latest

RUN apk --no-cache add ca-certificates

COPY --from=build /api  /usr/local/bin/api
COPY --from=build /seed /usr/local/bin/seed

# Entrypoint: seed the demo user ONLY in development, then start the API server.
# The seed creates a user with a well-known API key, so it must never run in
# production (APP_ENV defaults to development when unset, matching config.Load).
COPY <<'EOF' /entrypoint.sh
#!/bin/sh
set -e
if [ "${APP_ENV:-development}" = "development" ]; then
  echo "→ APP_ENV=development: running demo seed…"
  seed
fi
echo "→ Starting API server…"
exec api
EOF

RUN chmod +x /entrypoint.sh

EXPOSE 8080
ENTRYPOINT ["/entrypoint.sh"]
