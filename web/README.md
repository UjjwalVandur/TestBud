# TestBud web

Next.js 16 (App Router) dashboard and marketing site for TestBud.

- **UI:** shadcn/ui (Radix, "Nova" style) on Tailwind CSS 4. Tokens live in `src/app/globals.css`: a neutral base, one indigo accent, and semantic tokens for status, HTTP methods and test categories, with light and dark themes via `next-themes`.
- **Auth:** Clerk (`@clerk/nextjs` v7). `src/proxy.ts` (Next 16's renamed middleware) establishes the session. The `(app)` route-group layout calls `auth.protect()`. Auth screens use Clerk's `shadcn` theme from `@clerk/ui/themes`.
- **Data:** TanStack Query. `src/lib/api.ts` is a typed client created with the Clerk session token (`useApi()` in `src/lib/queries.ts`); query keys and hooks live in `src/lib/queries.ts`.

## Routes

| Group | Routes |
|---|---|
| `(marketing)` | `/` landing page (public) |
| `(auth)` | `/sign-in`, `/sign-up` (public) |
| `(app)` | `/dashboard`, `/projects`, `/projects/[id]` (spec versions, hosts, variables), `/schemas/[id]` (endpoints), `/schemas/[id]/runs`, `/schemas/[id]/runs/[runId]`, `/schemas/[id]/coverage`, `/schemas/[id]/regression`, `/settings` (API keys) |

## Develop

```bash
npm ci
npm run dev        # http://localhost:3000
npm run lint && npx tsc --noEmit && npm run build
```

| Variable | Purpose |
|---|---|
| `NEXT_PUBLIC_API_URL` | Go API base URL (default `http://localhost:8080`) |
| `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY`, `CLERK_SECRET_KEY` | Clerk keys. Leave unset in development to use Clerk **keyless mode** (temporary keys in `.clerk/`, git-ignored). |

The Go API must list the dashboard origin in `CORS_ORIGINS`, and must use the same Clerk instance's `CLERK_SECRET_KEY`.

## Smoke tests (Playwright)

```bash
npx playwright install chromium   # once
npm run test:e2e                  # starts next dev on :3100
```

The tests need a Clerk *development* instance (`CLERK_PUBLISHABLE_KEY` / `CLERK_SECRET_KEY`, or the keyless instance created by `npm run dev`). They sign in with Clerk testing tokens. In CI they run when the `CLERK_E2E_PUBLISHABLE_KEY` / `CLERK_E2E_SECRET_KEY` repository secrets are set.

## Claude Code MCP servers

The repository root `.mcp.json` configures the **shadcn** MCP (browse and add components) and the **Playwright** MCP (drive a browser to check the UI). Restart Claude Code to load them.
