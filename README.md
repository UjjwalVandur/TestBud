# TestBud

Automated API Test Case Generator & Execution Platform.

TestBud is a portfolio-grade, production-style platform built entirely on free-tier infrastructure. It parses OpenAPI 3.x / Swagger 2.x schemas, automatically generates positive, negative, boundary, and security test cases, and executes them concurrently against a target live API.

> **Status:** pre-production. The original 8-week build is complete; the project is now being hardened for a public launch in phases (security & multi-tenancy, deterministic generator overhaul, frontend rebuild, async execution, observability). See [`docs/PROGRESS.md`](docs/PROGRESS.md) and [`docs/CHANGELOG.md`](docs/CHANGELOG.md).

---

## Architecture & Core Modules

1. **Schema Parser**: Validates and normalizes **OpenAPI/Swagger** schemas (via `kin-openapi`) and **Bruno API Client files** (`.bru` or `.zip` collections) with an intelligent schema inferencer. All `$ref`s (schemas, parameters, responses, examples) are inlined into each endpoint, so referenced components are fully visible to generation and validation. Recursive schemas are truncated safely.
2. **Test Generator** (v2): A rule-based, **deterministic** engine (see [Test generation](#test-generation)). Every case comes from a named rule and carries a stable case key. Expectations are derived from the spec's documented responses.
3. **Background Execution Engine**: Runs are queued and executed in the background (`internal/runner`), with a limit on concurrent runs (`MAX_CONCURRENT_RUNS`). Within a run, a worker pool of **10 concurrent workers** sends requests through an SSRF-guarded HTTP client (10s timeout). Runs report live progress, can be cancelled, and are capped by `RUN_TIMEOUT`. It checks status expectations and **validates response bodies against the documented schema**, and records why a case failed along with a short excerpt of the response.
4. **Deduplication Engine**: Endpoint-level hash matching (`endpoint_hash`, covering parameters, request and responses). Test cases are regenerated only for new or modified endpoints, or when they came from an older generator version.
5. **Execution Retention Policy**: An in-process background job runs shortly after boot and then every 24 hours. It deletes runs (and their executions) older than 90 days, keeping usage under Neon's 512MB free-tier cap.
6. **Coverage Analyzer**: Computes endpoint coverage %, category coverage breakdown, response code distribution, and field coverage for each schema version.
7. **Regression Detector**: Diffs parsed internal representations between schema versions; flags added, removed, and modified endpoints (parameters, request/response schemas, auth changes). When only `AuthRequired` changes, non-security test cases are preserved and only security cases are regenerated.
8. **Dashboard APIs**: REST endpoints for schema listing, detail views with test case breakdowns, and execution history with summary statistics.
9. **Frontend Dashboard**: Next.js 16 + Tailwind CSS 4 + Clerk application with schema management, execution control, coverage analytics, and regression diff visualization.
10. **CI/CD CLI**: Standalone Go binary (`cmd/cli`) that automates upload → execute → report in a single command, with configurable pass rate thresholds and structured exit codes for pipeline gating.

---

## Test generation

Generation is deterministic: the same spec always yields byte-identical test cases (`internal/generator/testdata/petstore-v1.golden.json` is the golden reference). Values come from the spec's `example`, `examples`, `default`, `const` or `enum` where available. Otherwise they are synthesized from type, format and constraints (with `allOf` merged, the first `oneOf`/`anyOf` variant chosen, and `readOnly` fields never sent). UUIDs are derived from a seed, not random.

| Rule | Category | What it checks | Passes when |
|---|---|---|---|
| `POS-VALID` | positive | All inputs valid | documented 2xx (plus a documented 404 for `/{id}` resources) **and** the body matches the response schema |
| `POS-REQUIRED-ONLY` | positive | Only required inputs | same as above |
| `NEG-MISSING-PARAM` / `NEG-MISSING-FIELD` | negative | One required parameter / body field omitted | any 4xx |
| `NEG-WRONG-TYPE-PARAM` / `NEG-WRONG-TYPE-FIELD` | negative | One value of the wrong type | any 4xx |
| `NEG-INVALID-ENUM` | negative | Value outside an enum | any 4xx |
| `NEG-MALFORMED-JSON` / `NEG-WRONG-BODY-TYPE` | negative | Broken JSON / wrong top-level type | any 4xx |
| `BND-RANGE` / `BND-LENGTH` / `BND-ITEMS` | boundary | One field at / just outside `minimum`/`maximum` (incl. exclusive), `minLength`/`maxLength`, `minItems`/`maxItems` | 2xx at the bound, 4xx outside |
| `SEC-NO-AUTH` | security | Protected endpoint without credentials | 401 or 403 |
| `SEC-OTHER-USER` | security | `/{id}` resource with `alt_auth_headers` | 403 or 404 (skipped if no alt headers) |
| `SEC-SQL-INJECTION` / `SEC-XSS` | security | Payload in every free-text input | no 5xx; XSS must not be reflected unescaped in HTML |
| `SEC-OVERSIZED-BODY` | security | 5 MB body on POST/PUT/PATCH | any 4xx |
| `SEC-RATE-LIMIT` | security | 30 rapid requests to login/token-like POST endpoints | 429 |

**Variables.** Generated IDs usually don't exist on your API. Set **project variables** (`PUT /api/projects/:id/variables`, or the Executions page) such as `{"petId": "42"}`. You can also pass `variables` per run. Values replace generated path, query and header parameters with the same name, except where a test deliberately sends a specific value (e.g. a boundary or a wrong type).

**Failures explain themselves.** For example: `expected status 4xx, got 201`, `response does not match schema: id: value must be an integer`, or a hint to set variables or `auth_headers`. A short excerpt of the failing response is stored too.

---

## Requirements

- Go 1.26 or newer (see `go.mod`)
- Node.js 20+ (frontend)
- PostgreSQL database (e.g. Neon free-tier, 1 branch)

---

## Configuration

Copy `.env.example` to `.env` and configure your credentials:

```env
APP_ENV=development
PORT=8080
DATABASE_URL=postgres://USER:PASSWORD@HOST.neon.tech/DBNAME?sslmode=require
AUTO_MIGRATE=true
```

> [!IMPORTANT]
> Always use Neon's pooled Postgres URL with `sslmode=require`. With `AUTO_MIGRATE=true`, the server applies the versioned SQL migrations in `internal/database/migrations` (goose) on startup. The baseline migration matches the schema the earlier GORM AutoMigrate created, so existing databases upgrade in place.

| Variable | Required | Description |
|---|---|---|
| `APP_ENV` | No (default `development`) | `development`, `test` or `production`. |
| `PORT` | No (default `8080`) | HTTP port. |
| `DATABASE_URL` | Yes | Postgres connection string. |
| `AUTO_MIGRATE` | No (default `true`) | Apply the versioned SQL migrations on startup. |
| `CORS_ORIGINS` | Production | Comma-separated allowed origins. Must be `https://` in production. |
| `CLERK_SECRET_KEY` | Production | Enables Clerk JWT auth for the dashboard. |
| `RUN_TIMEOUT` | No (default `15m`) | Maximum execution time of one run (`1m`–`2h`). |
| `MAX_CONCURRENT_RUNS` | No (default `2`) | Runs executing at the same time; more are queued (`1`–`20`). |
| `TARGET_POLICY` | No (default `strict` in production, `permissive` otherwise) | `strict`: public, verified targets only (required in production). `permissive`: any http(s) target, for local development. |
| `SENTRY_DSN` | No | Enables Sentry error monitoring, tracing and log forwarding. Unset = nothing is sent. |
| `SENTRY_ENVIRONMENT` | No (default `APP_ENV`) | Environment name shown in Sentry. |
| `SENTRY_RELEASE` | No (default `RENDER_GIT_COMMIT`) | Release identifier attached to events. |
| `SENTRY_TRACES_SAMPLE_RATE` | No (default `0.1` in production, `1.0` otherwise) | Fraction of requests traced (`0`–`1`). |

Configuration is validated at startup and the server refuses to boot with an invalid config. Real environment variables take precedence over `.env`. In production the demo user is **never** seeded: the API image does not run the seed at all (docker-compose runs it as a one-shot service in development), and `cmd/seed` refuses to run when `APP_ENV=production`.

For deployment, monitoring, backups and the go-live checklist see [docs/OPERATIONS.md](docs/OPERATIONS.md).

---

## Docker Quickstart

The fastest way to run the full platform (database + backend + frontend + mock API):

```bash
docker compose up -d
```

This starts 4 services:

| Service | URL | Purpose |
|---|---|---|
| `db` | `localhost:5432` | PostgreSQL 16 |
| `backend` | `http://localhost:8080` | Go API server |
| `frontend` | `http://localhost:3000` | Next.js dashboard |
| `mock-target` | `http://localhost:8090` | Sample Petstore API |

A one-shot `seed` service creates a demo user once the backend is healthy (development only):
- **API Key:** `testbud-demo-key-2026`

For a full walkthrough of every feature, see [DEMO.md](DEMO.md).

To tear down:

```bash
docker compose down -v
```

---

## Development

CI (`.github/workflows/ci.yml`) runs on every PR: a gitleaks secret scan of the git history (allowlist in `.gitleaks.toml`), `go build`, `go vet`, `golangci-lint` (config in `.golangci.yml`), `go test -race`, frontend `lint` + `tsc` + `next build`, and Docker image builds. Dependabot (`.github/dependabot.yml`) opens weekly dependency PRs against `release`. Run the same checks locally with:

```bash
go vet ./... && golangci-lint run ./... && go test -race ./... -count=1
cd web && npm run lint && npx tsc --noEmit && npm run build
```

Branching: `main` ← `release` ← `feature/*`. Feature PRs target `release`; `release` is merged into `main` at the end of each phase.

## Running the Platform (Manual)

### Running Tests

Run all unit and integration tests across the codebase:

```bash
go test ./... -count=1

# Include Postgres integration tests (repositories + migrations):
docker run -d --name testbud-pg -p 55432:5432 -e POSTGRES_USER=testbud -e POSTGRES_PASSWORD=testbud postgres:16-alpine
TEST_DATABASE_URL="postgres://testbud:testbud@localhost:55432/postgres?sslmode=disable" go test ./... -count=1
```

### Starting the Server

```bash
go run ./cmd/api
```

---

## API Endpoints

All `/api/*` endpoints require authentication, using one of:
- `X-API-Key: <your-key>` header (CLI / programmatic access). Create keys in the dashboard **Settings** page or via `POST /api/keys`; only a SHA-256 hash is stored.
- `Authorization: Bearer <clerk-session-jwt>` header (web dashboard; requires `CLERK_SECRET_KEY` on the backend)

**Tenancy.** Every schema belongs to a project, and every project has exactly one owner. Any resource outside your projects returns `404`, exactly as a missing one would.

**Errors.** Every error response has the shape `{"error": "<message>", "code": "<stable_code>"}`. For example: `schema_not_found`, `target_not_verified`, `target_not_allowed`, `run_in_progress`, `daily_run_limit`, `rate_limited`. Internal errors return `500` with `internal_error` and never include internal details.

**Limits (per account).** 10 projects, 50 schema versions per project, 500 endpoints per schema, 5,000 test cases per run, 50 runs per 24 h, one run at a time, 10 verified targets per project, 10 API keys. On top of these there is a rate limit of 10 requests/s with bursts of 40.

**Target policy.** With `TARGET_POLICY=strict` (required in production), runs may only reach public IP addresses. The target host must also be verified for the project first (see *Projects & target verification* below). The address check runs after DNS resolution, and redirects are not followed. `permissive` allows any http(s) target, including localhost, and is meant for local development only.

### Projects & target verification

```bash
# Create / list projects
curl -X POST http://localhost:8080/api/projects -H "X-API-Key: $KEY" -H "Content-Type: application/json" -d '{"name":"Payments API"}'
curl http://localhost:8080/api/projects -H "X-API-Key: $KEY"

# Register a host for verification. The response includes the DNS TXT record and the HTTPS file to publish.
curl -X POST http://localhost:8080/api/projects/$PROJECT/targets -H "X-API-Key: $KEY" -H "Content-Type: application/json" -d '{"host":"api.example.com"}'

# After publishing either proof:
curl -X POST http://localhost:8080/api/projects/$PROJECT/targets/$TARGET/verify -H "X-API-Key: $KEY"
```

You can prove ownership of a host in either of two ways:
- a TXT record at `_testbud-verify.<host>` with the value `testbud-verify=<token>`;
- `https://<host>/.well-known/testbud-verify.txt` returning the token.

### API keys

```bash
curl -X POST http://localhost:8080/api/keys -H "X-API-Key: $KEY" -H "Content-Type: application/json" -d '{"name":"GitHub Actions"}'  # returns the key ONCE
curl http://localhost:8080/api/keys -H "X-API-Key: $KEY"
curl -X DELETE http://localhost:8080/api/keys/$KEY_ID -H "X-API-Key: $KEY"
```

### 1. Health Checks
`/health` is the liveness probe (the process is serving HTTP). `/ready` is the readiness probe: it also pings the database and returns `503 {"status":"unavailable"}` when it is unreachable.

```bash
curl http://localhost:8080/health
curl http://localhost:8080/ready
```

Every response carries an `X-Request-ID` header (an incoming one is reused if it is short and log-safe). The same ID appears as `request_id` in the JSON logs, as a tag on Sentry events, and in the body of `500` responses, so a user can quote it in a bug report.

### 2. Upload OpenAPI Schema
Parses, deduplicates, and generates test cases for an OpenAPI schema.

```bash
curl -X POST http://localhost:8080/api/schemas \
  -H "X-API-Key: your_user_api_key" \
  -F "project_id=00000000-0000-0000-0000-000000000001" \
  -F "version=1.0.0" \
  -F "file=@openapi.json"
```

### 3. Run the tests
Runs are **asynchronous**: starting one returns `202 Accepted` immediately with a queued run, which then executes in the background.

```bash
curl -X POST http://localhost:8080/api/schemas/$SCHEMA_ID/runs \
  -H "X-API-Key: your_user_api_key" \
  -H "Content-Type: application/json" \
  -d '{
    "target_url": "http://localhost:8081",
    "auth_headers": {
      "Authorization": "Bearer valid_target_api_jwt"
    },
    "alt_auth_headers": {
      "Authorization": "Bearer alt_user_target_api_jwt"
    }
  }'
```

Then poll the run and fetch its results:

```bash
curl http://localhost:8080/api/runs/$RUN_ID -H "X-API-Key: $KEY"             # status + progress
curl -X POST http://localhost:8080/api/runs/$RUN_ID/cancel -H "X-API-Key: $KEY"
curl "http://localhost:8080/api/schemas/$SCHEMA_ID/executions?run_id=$RUN_ID" -H "X-API-Key: $KEY"
curl "http://localhost:8080/api/schemas/$SCHEMA_ID/runs?limit=25&before=$QUEUED_AT" -H "X-API-Key: $KEY"  # history, newest first
```

- **Status** is `queued`, `running`, `completed`, `failed` or `cancelled`.
- **Progress:** `planned_total` is the number of test cases the run will execute; `total`, `passed`, `failed` and `skipped` update as it goes. Skipped cases need configuration you didn't provide, e.g. `alt_auth_headers`.
- **One active run per account.** A second one gets `409 run_in_progress`. Runs are capped at `RUN_TIMEOUT` (default 15 minutes).
- **Credentials are never persisted.** `auth_headers` and `alt_auth_headers` exist only in memory for the duration of the run. A run interrupted by a restart or deploy is therefore marked `failed` ("interrupted by a server restart; start the run again") with its partial results kept; it can't be resumed.
- **Legacy:** `POST /api/schemas/:id/executions` still exists. It starts a run and waits for it to finish (synchronous), so large suites can hit proxy timeouts. Prefer `/runs`.

#### JSON Payload Attributes:
- `target_url` (string, required): The root URL of the target API instance being tested. Under the strict target policy its host must be verified for the schema's project.
- `auth_headers` (object, optional): Default/valid headers supplied to standard authenticated routes.
- `variables` (object, optional): Overrides project variables for this run, e.g. `{"petId": "42"}`.
- `alt_auth_headers` (object, optional): Alternative headers supplied to check cross-user authorization boundaries (e.g. User B's token sent to check User A's endpoints to expect `403 Forbidden`).

### 4. Get Coverage Report
Computes and returns the coverage analytics for the specified schema based on its latest execution results.

```bash
curl http://localhost:8080/api/schemas/00000000-0000-0000-0000-000000000001/coverage \
  -H "X-API-Key: your_user_api_key"
```

#### Response JSON:
- `schema_id` (string): The schema UUID.
- `endpoint_pct` (number): Percentage of endpoints with at least one executed test case.
- `categories` (object): Per-category breakdown (`positive`, `negative`, `boundary`, `security`) with `total`, `executed`, and `pct` fields.
- `response_codes` (object): Frequency distribution of HTTP status codes returned by the target API.
- `fields` (object): Field coverage with `total`, `covered`, and `pct` — percentage of schema-defined request fields covered by test case payloads.
- `generated_at` (string): ISO 8601 timestamp of when the report was computed.

### 5. Get Regression Report
Computes the diff between the specified schema and its predecessor in the same project.

```bash
curl http://localhost:8080/api/schemas/00000000-0000-0000-0000-000000000001/regression \
  -H "X-API-Key: your_user_api_key"
```

#### Response JSON:
- `base_schema_id` (string): UUID of the predecessor schema (null UUID if first upload).
- `target_schema_id` (string): UUID of the target schema.
- `added` (array): Endpoints present in target but absent from the predecessor.
- `removed` (array): Endpoints present in the predecessor but absent from the target.
- `modified` (array): Endpoints present in both but with changes. Each entry includes:
  - `method` (string): HTTP method.
  - `path` (string): Endpoint path.
  - `parameters_changed` (bool): Whether parameters differ.
  - `request_schema_changed` (bool): Whether the request schema differs.
  - `response_schema_changed` (bool): Whether the response schema differs.
  - `auth_changed` (bool): Whether the `AuthRequired` flag differs.

### 6. List Schemas
Returns all schemas uploaded by the authenticated user.

```bash
curl http://localhost:8080/api/schemas \
  -H "X-API-Key: your_user_api_key"
```

Optional query parameter: `?project_id=<UUID>` to filter by project.

### 7. Get Schema Detail
Returns full schema details with endpoints and per-endpoint test case counts.

```bash
curl http://localhost:8080/api/schemas/00000000-0000-0000-0000-000000000001 \
  -H "X-API-Key: your_user_api_key"
```

### 8. List Executions
Returns execution history with summary statistics for a schema.

```bash
curl http://localhost:8080/api/schemas/00000000-0000-0000-0000-000000000001/executions \
  -H "X-API-Key: your_user_api_key"
```

---

## Frontend Dashboard

The frontend is a Next.js 16 application in the `web/` directory.

### Running the Frontend

```bash
cd web
npm install
npm run dev
```

The dashboard runs at `http://localhost:3000` and communicates with the Go backend at `http://localhost:8080`.

Configure your API key via the Settings modal in the top-right corner of the dashboard.

### Environment Variables

| Variable | Default | Description |
|---|---|---|
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | Backend API base URL |
| `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY` | — | Clerk publishable key (required to build) |
| `CLERK_SECRET_KEY` | — | Clerk secret key used by the Next.js proxy |
| `NEXT_PUBLIC_SENTRY_DSN` | — | Enables Sentry in the browser and Next.js server (build time). Unset = off. |
| `NEXT_PUBLIC_SENTRY_ENVIRONMENT` | `NODE_ENV` | Environment name shown in Sentry |
| `SENTRY_AUTH_TOKEN` | — | Build-time only (CI/Vercel secret): uploads source maps for readable stack traces. Never commit it. |

---

## CI/CD Integration

TestBud includes a standalone CLI binary for pipeline automation.

### Build the CLI

```bash
go build -o testbud-cli ./cmd/cli
```

### Usage

```bash
testbud-cli \
  --api-url https://testbud.example.com \
  --api-key YOUR_API_KEY \
  --project-id YOUR_PROJECT_UUID \
  --version "1.0.0" \
  --schema-file ./openapi.yaml \
  --target-url https://staging-api.example.com \
  --auth-headers '{"Authorization": "Bearer token"}' \
  --fail-threshold 100
```

### Flags

| Flag | Required | Description |
|---|---|---|
| `--api-url` | Yes | TestBud backend URL |
| `--api-key` | Yes | User API key |
| `--project-id` | Yes | Project UUID |
| `--version` | Yes | Schema version string |
| `--schema-file` | Yes | Path to OpenAPI/Swagger file |
| `--target-url` | Yes | Target API base URL |
| `--auth-headers` | No | JSON string of auth headers |
| `--alt-auth-headers` | No | JSON string of alt auth headers |
| `--fail-threshold` | No | Minimum pass rate % (default: 100) |
| `--timeout` | No | Maximum time to wait for the run (default: `20m`). On timeout the run is cancelled and the CLI exits with code 2. |

### Exit Codes

| Code | Meaning |
|---|---|
| `0` | Pass rate ≥ threshold |
| `1` | Pass rate < threshold (blocks pipeline) |
| `2` | Infrastructure error (bad flags, network, etc.) |

### GitHub Actions Example

See [`examples/github-actions-testbud.yml`](examples/github-actions-testbud.yml) for a drop-in workflow template to copy into *your* API repository's `.github/workflows/`.

---

## Demo

TestBud ships with everything needed for a self-contained demo:

- **Sample schemas:** `examples/petstore-v1.yaml` and `examples/petstore-v2.yaml`
- **Mock target API:** `examples/mock-server/` (Go stdlib HTTP server)
- **Step-by-step guide:** [DEMO.md](DEMO.md)
