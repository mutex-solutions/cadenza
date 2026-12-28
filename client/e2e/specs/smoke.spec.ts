import { expect, test } from "../src/fixtures.ts";

// Not a test-guide case: proves the harness (real server, real CLI seed,
// signed-in browser) on whatever web app main has today.

test("the seeded scenario reaches the web app", async ({ app, page }) => {
  await app.gotoLibrary();
  // By date, a day shows its first five.
  await page.getByRole("button", { name: /^Show \d+ more in Today$/ }).click();
  for (const title of ["Checkout redesign", "Checkout tests", "Pick a job queue", "Release notes 0.1.7"]) {
    await expect(page.getByText(title).first()).toBeVisible();
  }
});

test("an artifact opens at its address with the agent's question", async ({ app, page }) => {
  await app.open("a3");
  await expect(page.getByText("Pick a job queue").first()).toBeVisible();
  await expect(page.getByText("River (Postgres)").first()).toBeVisible();
});

test("an artifact posted while the app is open shows up", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(page.getByText("Checkout redesign").first()).toBeVisible();
  await app.arrive("smoke-arrival", { session: "s5", title: "Smoke arrival", template: "release-notes", data: { version: "0.1.8" } });
  await app.showNew();
  await expect(page.getByText("Smoke arrival").first()).toBeVisible();
});
