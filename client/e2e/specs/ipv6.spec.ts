// A server opened by a bare IPv6 address. WebKit (Safari's engine) hides the cookies from the page there, so the page
// takes the value each change carries from the server's answer. Runs in Chromium, Firefox and WebKit.
import { expect, test, type Page } from "@playwright/test";
import { writeCanvas } from "../src/canvas.ts";
import { keepFromCrashing } from "../src/firefox.ts";
import { signInOwner } from "../src/owner.ts";
import { startServer, type OwnServer } from "../src/server.ts";

const password = "e2e owner password, not a secret";
let server: OwnServer;

test.beforeEach(async ({ context }) => {
  await keepFromCrashing(context);
  server = await startServer({}, "[::1]");
});

test.afterEach(async () => server?.stop());

async function signOut(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Sign out", exact: true }).first().click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in with the password" }).click();
  await expect(page.getByRole("link", { name: "Skip to content" })).toBeAttached({ timeout: 15_000 });
}

test("at a bare IPv6 address one sets the password, writes, signs out and signs in", async ({ page }) => {
  const refused: string[] = [];
  page.on("response", (r) => {
    if (r.status() === 403) refused.push(`${r.request().method()} ${r.url()}`);
  });
  await page.goto(server.url);
  await page.getByLabel("Password").fill(password);
  await page.getByLabel("Type it again").fill(password);
  await page.getByRole("button", { name: "Save password" }).click();
  // Straight in, without a second sign-in.
  await page.getByRole("button", { name: "Not now", exact: true }).click();

  await page.goto(`${server.url}/new`);
  await writeCanvas(page, "Shopping\nMilk.");

  await page.goto(`${server.url}/settings/server`);
  await signOut(page);
  await signIn(page);
  await page.goto(`${server.url}/new`);
  await writeCanvas(page, "Plans\nSwim.");
  await page.goto(`${server.url}/settings/server`);
  await signOut(page);
  // The server ended the session too.
  await page.goto(server.url);
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  expect(refused).toEqual([]);
});

test("at a bare IPv6 address the page that signed somebody in signs the phone app in too", async ({ page }) => {
  await signInOwner(server.url);
  const app = new URLSearchParams({ app_challenge: "c".repeat(43), app_redirect: "cadenza://signin" });
  await page.goto(`${server.url}/signin?${app}`);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in with the password" }).click();
  await expect(page.getByRole("heading", { name: "Sign in the app?" })).toBeVisible();
  const code = page.waitForResponse(/\/api\/v1\/auth\/app\/code$/);
  await page.getByRole("button", { name: "Sign in the app" }).click();
  expect((await code).status()).toBe(200);
});
