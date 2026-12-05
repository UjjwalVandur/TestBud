import { defineConfig, devices } from "@playwright/test";

/**
 * Smoke tests for the TestBud dashboard.
 *
 * Requires a Clerk *development* instance: set CLERK_PUBLISHABLE_KEY and
 * CLERK_SECRET_KEY (or run `next dev` once without keys to use Clerk keyless
 * mode, which writes them to .clerk/.tmp/keyless.json). Tests sign in with
 * Clerk testing tokens, the supported way past bot protection in E2E.
 *
 *   npm run test:e2e                      # starts `next dev` on :3100
 *   E2E_BASE_URL=http://localhost:3000 npm run test:e2e   # use a running server
 */
const PORT = 3100;
const baseURL = process.env.E2E_BASE_URL ?? `http://localhost:${PORT}`;

export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  fullyParallel: false,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["github"], ["html", { open: "never" }]] : "list",
  globalSetup: "./e2e/global-setup.ts",
  use: {
    baseURL,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : {
        command: `npx next dev -p ${PORT}`,
        url: baseURL,
        reuseExistingServer: !process.env.CI,
        timeout: 120_000,
      },
});
