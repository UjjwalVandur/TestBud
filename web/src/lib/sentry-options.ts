// Options shared by the browser, Node.js and edge Sentry SDKs.
// Sentry is off unless NEXT_PUBLIC_SENTRY_DSN is set at build time.
const dsn = process.env.NEXT_PUBLIC_SENTRY_DSN;

export const sentryOptions = {
  dsn,
  enabled: Boolean(dsn),
  environment: process.env.NEXT_PUBLIC_SENTRY_ENVIRONMENT ?? process.env.NODE_ENV,
  // Every trace in development, 10% in production (free-tier quota).
  tracesSampleRate: process.env.NODE_ENV === "development" ? 1.0 : 0.1,
  // No IP addresses or user identity.
  dataCollection: { userInfo: false },
};
