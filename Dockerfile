# Images are pinned by digest; Dependabot (.github/dependabot.yml) proposes updates.

# ── Stage 1: Build ──────────────────────────────────────────────
FROM golang:1.26-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/api  ./cmd/api \
 && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/seed ./cmd/seed

# ── Stage 2: Runtime ────────────────────────────────────────────
# Distroless static: CA certificates and tzdata, no shell or package manager,
# runs as uid 65532 (nonroot).
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

COPY --from=build /out/api  /usr/local/bin/api
# The demo seed is NOT run by this image. docker-compose runs it as a one-shot
# service in development; it refuses to run when APP_ENV=production.
COPY --from=build /out/seed /usr/local/bin/seed

USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s CMD ["/usr/local/bin/api", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/api"]
