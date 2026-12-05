# Operations

How TestBud runs in production, how to watch it, and what to check before going live.

## Topology (free tier)

| Component | Host | Notes |
|---|---|---|
| API (`Dockerfile`) | Render free web service (`render.yaml`) | Sleeps after ~15 min idle. A cold start takes ~30–60 s. Runs interrupted by sleep, restart or deploy are marked failed at the next boot. |
| Dashboard (`web/`) | Vercel | Next.js 16 standalone build. |
| Database | Neon Postgres (512 MB) | Use the **pooled** URL with `sslmode=require`. It autosuspends when idle; the first query wakes it in about 1 s. |
| Monitoring | Sentry (free Developer plan) | Projects `testbud-server` and `testbud-frontend` in org `testbudme`. |

## Images

- **API:** multi-stage build to `gcr.io/distroless/static-debian13:nonroot`.
  - No shell or package manager. Runs as uid 65532.
  - Static, stripped binaries.
  - `HEALTHCHECK` runs `api healthcheck`, which probes `/health`.
  - The demo seed binary ships in the image, but the image never runs it; it refuses to run with `APP_ENV=production`.
- **Web:** `node:24-alpine` (current LTS). Runs as the `node` user. `HEALTHCHECK` probes `/`.
- **Pinning:** base images are pinned by tag **and** digest. Dependabot proposes digest updates weekly (`.github/dependabot.yml`), along with Go, npm and GitHub Actions updates. All Dependabot PRs target `release`.

## Health checks

| Endpoint | Meaning | Use for |
|---|---|---|
| `GET /health` | The process is serving HTTP. | Platform liveness checks (Render `healthCheckPath`), container `HEALTHCHECK`. |
| `GET /ready` | Also pings the database (3 s timeout). Returns `503` when it fails. | Uptime monitors, deploy smoke checks. Not used for liveness, so a slow-waking Neon database doesn't cause restart loops. |

## Logs, request IDs and tracing

- **Logs:** JSON on stdout. Every request produces one `request completed` line with `method`, `route` (the route template, not the raw path), `path`, `status`, `duration_ms`, `bytes` and `request_id`.
- **Request IDs:** every response has an `X-Request-ID` header.
  - An incoming ID is reused when it is at most 64 characters of `[A-Za-z0-9._-]`; otherwise a UUID is generated.
  - Any log record made with the request context carries the same ID, Sentry events are tagged `request_id`, and `500` responses include it in the body.
  - Search Render logs or Sentry by this ID when a user reports a problem.
- **Sentry (backend):** enabled by `SENTRY_DSN`.
  - Unexpected (`500`) errors and panics become Issues.
  - Requests are traced at `SENTRY_TRACES_SAMPLE_RATE` (default 0.1 in production).
  - Info and above logs go to Sentry Logs, except routine access logs; access logs with a 5xx status are still forwarded.
  - The release defaults to `RENDER_GIT_COMMIT`.
- **Sentry (frontend):** enabled by `NEXT_PUBLIC_SENTRY_DSN` at build time.
  - Captures browser, server-component and route errors, plus `console.warn` and `console.error` as logs.
  - Traces are sampled at 10% in production.
  - Browser traces continue into the API (the CORS policy allows `sentry-trace` and `baggage`).
  - No Session Replay.
- **Privacy:**
  - The SDKs don't send user identity. The backend scrubs `Authorization`, `X-API-Key`, cookies and request bodies before sending.
  - Sentry may still infer a location from the sender's IP at ingest. To prevent this, enable **Project Settings → Security & Privacy → Prevent Storing of IP Addresses** in both projects.
- **Source maps:** set `SENTRY_AUTH_TOKEN` (an org auth token with `project:releases` scope) as a Vercel environment variable or CI secret. `withSentryConfig` uploads the maps during `next build`. For the Docker image, pass it as a BuildKit secret (`--secret id=sentry_auth_token,env=SENTRY_AUTH_TOKEN`), never as a build arg.

## Backups and restore (Neon)

- **Built-in:** Neon keeps point-in-time history (the free plan has a short restore window, currently about 24 h; check the Neon console for your project's current value).
  - To restore, create a branch from a timestamp before the incident (Console → Branches → Create branch → *Past data*).
  - Verify the data on that branch, then point `DATABASE_URL` at it, or use *Restore* to reset the main branch.
- **Logical backup:** take one before risky migrations, and weekly once there are real users. Store dumps outside Neon (e.g. a private bucket) and never commit them.

  ```bash
  pg_dump "$DATABASE_URL_DIRECT" --format=custom --no-owner --file=testbud-$(date +%F).dump
  ```

  Use Neon's **direct** (non-pooled) URL for `pg_dump`/`pg_restore`.
- **Restore into an empty database:**

  ```bash
  pg_restore --no-owner --dbname "$DATABASE_URL_DIRECT" testbud-YYYY-MM-DD.dump
  ```

  Migrations are versioned (goose). A restored database keeps its `goose_db_version` table, and the API applies only newer migrations at boot.
- **Retention keeps storage bounded:** runs older than 90 days and their executions are deleted daily. Watch the Neon storage graph and alert yourself before the 512 MB limit.

## Production checklist

Configuration (Render):
- [ ] `APP_ENV=production`. The config validator then enforces `CLERK_SECRET_KEY`, `https://` CORS origins and the strict target policy.
- [ ] `DATABASE_URL` is the Neon pooled URL with `sslmode=require`.
- [ ] `CORS_ORIGINS` lists only the real dashboard origins.
- [ ] `SENTRY_DSN` is set to the `testbud-server` DSN. Leave the sample rate at its default unless you are short of quota.

Configuration (Vercel):
- [ ] `NEXT_PUBLIC_API_URL`, `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY` and `CLERK_SECRET_KEY` use **production** Clerk instance keys.
- [ ] `NEXT_PUBLIC_SENTRY_DSN` is set to the `testbud-frontend` DSN, and `SENTRY_AUTH_TOKEN` is a secret, so source maps upload.

Repository:
- [ ] Branch protection on `main` and `release`: require the CI checks (including *Secret scan*) and a PR.
- [ ] GitHub secret scanning and push protection are on (they are for this public repo). Turn on Dependabot security updates.
- [ ] No `.env` and no `web/.clerk/` committed (both are git-ignored).

Sentry:
- [ ] *Prevent Storing of IP Addresses* is enabled in both projects.
- [ ] An alert rule for new issues in production, routed to email.
- [ ] Watch the spend and quota page after launch, and lower the sample rates if needed.

Smoke test after each deploy:
- [ ] `curl -fsS https://<api>/ready` returns `{"status":"ok"}`.
- [ ] Sign in on the dashboard, upload `examples/petstore-v1.yaml` and start a run against a verified target.
- [ ] Sentry shows the new release with no new issues.
