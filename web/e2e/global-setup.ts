import { clerkSetup } from "@clerk/testing/playwright";
import fs from "node:fs";
import path from "node:path";

/** Loads Clerk keys (env, or the keyless dev instance) and fetches a testing token. */
export default async function globalSetup() {
  const keyless = path.join(__dirname, "..", ".clerk", ".tmp", "keyless.json");
  if ((!process.env.CLERK_SECRET_KEY || !process.env.CLERK_PUBLISHABLE_KEY) && fs.existsSync(keyless)) {
    const k = JSON.parse(fs.readFileSync(keyless, "utf8"));
    process.env.CLERK_SECRET_KEY ??= k.secretKey;
    process.env.CLERK_PUBLISHABLE_KEY ??= k.publishableKey;
  }
  if (!process.env.CLERK_SECRET_KEY || !process.env.CLERK_PUBLISHABLE_KEY) {
    throw new Error("E2E tests need CLERK_PUBLISHABLE_KEY and CLERK_SECRET_KEY for a Clerk development instance.");
  }
  await clerkSetup();
}
