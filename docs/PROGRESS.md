# Progress

| Roadmap Item | Status | Date / Commit |
|---|---|---|
| Week 1: Go module initialized | done | 2026-06-20 / 27eb79b |
| Week 1: Gin server skeleton with `/health` | done | 2026-06-20 / 27eb79b |
| Week 1: Viper `.env` config and Neon GORM connection | done | 2026-06-20 / 27eb79b |
| Week 1: GORM models for `users`, `schemas`, `endpoints` | done | 2026-06-20 / 27eb79b |
| Week 1: Schema upload endpoint `POST /api/schemas` | done | 2026-06-20 / 27eb79b |
| Week 1: kin-openapi parser and normalized endpoint persistence | done | 2026-06-20 / 27eb79b |
| Week 1: Parser and upload service tests | done | 2026-06-20 / 27eb79b |
| Week 1: README setup instructions | done | 2026-06-20 / 27eb79b |
| Verification: run `go test ./...` | done | 2026-06-26 / 27eb79b |
| Code Review: API key auth middleware (DEV-5) | done | 2026-06-28 |
| Code Review: Fix swallowed error in endpointHash (DEV-4) | done | 2026-06-28 |
| Code Review: GORM models for test_cases, executions, coverage_reports (DEV-3) | done | 2026-06-28 |
| Code Review: Router interface fix (DEV-1) | done | 2026-06-28 |
| Code Review: Schema-level dedup (DEV-2) | done | 2026-06-28 |
| Code Review: Tests for config, router, service validation, swagger fields (DEV-6/7/8/9) | done | 2026-06-28 |
| Week 2: Test Generator Engine | done | 2026-06-28 |
| Code Review 2: Fix oversized body, swallowed errors, GeneratedAt, granular negative generation (DEV-10/11/14/16/17) | done | 2026-06-28 |
| Week 3: Concurrent Execution Engine | done | 2026-07-13 |
| Week 4: Coverage Analytics | done | 2026-07-16 |
| Week 5: Regression Detection | done | 2026-07-18 |
| Week 6: Dashboard APIs + Frontend | done | 2026-07-23 |
| Week 7: CI/CD Automation | done | 2026-07-30 |
| Week 8: Polish + Demo | done | 2026-07-31 |

## Production-readiness roadmap

Plan: phases 0–5 (foundation → security & tenancy → deterministic generator → frontend rebuild → async execution → observability). Branching: `main` ← `release` ← `feature/phase-N-*`.

| Phase | Status | Date / Branch |
|---|---|---|
| Phase 0: Foundation & cleanup (CI, lint, config validation, prod seed guard, AI removal, docs) | done | 2026-12-05 / feature/phase-0-foundation |
| Phase 1: Security, tenancy & data model (migrations, projects, runs, ownership checks, SSRF guard, target verification, hashed API keys, quotas, rate limits) | done | 2026-12-05 / feature/phase-1-security-tenancy |
| Phase 2: Deterministic generation engine overhaul ($ref inlining, rule registry, spec-driven expectations, response schema validation, variables, golden tests) | done | 2026-12-05 / feature/phase-2-deterministic-generator |
| Phase 3: Frontend rebuild (landing page, shadcn design system, app shell, run pages, E2E smoke tests) | done | 2026-12-05 / feature/phase-3-frontend-rebuild |
| Phase 4: Async execution engine (background runner, progress, cancel, timeouts, shutdown handling, paging, async CLI) | done | 2026-12-06 / feature/phase-4-async-runs |
| Phase 5: Observability & operations (Sentry errors/tracing/logs, request IDs, /ready, distroless non-root images, Dependabot, secret scan, operations guide) | done | 2026-12-06 / feature/phase-5-observability |
