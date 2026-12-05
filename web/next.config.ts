import type { NextConfig } from "next";
import { withSentryConfig } from "@sentry/nextjs/config";

const nextConfig: NextConfig = {
  output: "standalone",
};

export default withSentryConfig(nextConfig, {
  org: "testbudme",
  project: "testbud-frontend",
  // Source maps are uploaded only when SENTRY_AUTH_TOKEN is set (CI / Vercel); never commit it.
  authToken: process.env.SENTRY_AUTH_TOKEN,
  widenClientFileUpload: true,
  // Only print source-map upload logs in CI.
  silent: !process.env.CI,
});
