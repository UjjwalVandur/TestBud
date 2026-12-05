import * as Sentry from "@sentry/nextjs";

import { sentryOptions } from "@/lib/sentry-options";

Sentry.init({
  ...sentryOptions,
  // Continue browser traces into the Go API (its CORS allows sentry-trace/baggage).
  tracePropagationTargets: [process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080"],
  integrations: [Sentry.consoleLoggingIntegration({ levels: ["warn", "error"] })],
});

export const onRouterTransitionStart = Sentry.captureRouterTransitionStart;
