import { clerk, setupClerkTestingToken } from "@clerk/testing/playwright";
import { expect, test } from "@playwright/test";

test.describe("public pages", () => {
  test("landing page explains the product and links to sign-up", async ({ page }) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1 })).toContainText("TestBud runs them");
    await expect(page.getByRole("link", { name: /Start testing your API|Open dashboard/ }).first()).toBeVisible();
    await expect(page.locator("#how-it-works")).toBeVisible();
  });

  test("signed-out visitors are sent to our sign-in page, not Clerk's hosted one", async ({ page, baseURL }) => {
    await page.goto("/dashboard");
    await expect(page).toHaveURL(/\/sign-in\?redirect_url=/);
    // Our own origin, not Clerk's hosted *.accounts.dev page.
    expect(new URL(page.url()).origin).toBe(new URL(baseURL!).origin);
    await expect(page.getByRole("heading", { name: /sign in/i })).toBeVisible({ timeout: 30_000 });
  });
});

test.describe("signed-in app", () => {
  const email = `e2e+clerk_test${Date.now() % 1_000_000}@example.com`;

  test.beforeAll(async () => {
    // Create a throwaway user through Clerk's Backend API.
    const res = await fetch("https://api.clerk.com/v1/users", {
      method: "POST",
      headers: { Authorization: `Bearer ${process.env.CLERK_SECRET_KEY}`, "Content-Type": "application/json" },
      body: JSON.stringify({ email_address: [email], password: `E2E-${Date.now()}-Passw0rd!`, skip_password_checks: true }),
    });
    expect(res.ok, await res.text()).toBeTruthy();
  });

  test("shows the app shell and navigates between sections", async ({ page }) => {
    await setupClerkTestingToken({ page });
    await page.goto("/sign-in");
    await clerk.signIn({ page, emailAddress: email });
    await page.goto("/dashboard");

    await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
    await expect(page.getByRole("button", { name: /Upload spec/ })).toBeVisible();

    await page.getByRole("link", { name: "Projects", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Projects", level: 1 })).toBeVisible();

    await page.getByRole("link", { name: "API keys" }).click();
    await expect(page.getByRole("heading", { name: "API keys", level: 1 })).toBeVisible();
  });
});
