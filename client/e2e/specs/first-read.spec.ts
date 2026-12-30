import { expect, test, type Page } from "@playwright/test";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { startServer, type OwnServer } from "../src/server.ts";

// A page opened in the moment its server starts again: one first read gets no answer, and everything after it does, the
// live connection at its first try too. The screen reads again by itself, once.

let server: OwnServer;
let token: string;
let artifact: string;

test.beforeAll(async () => {
  server = await startServer();
  const owner = await signInOwner(server.url);
  token = owner.token;
  const draft = await owner.client.call("draft-save", { body: { title: "First plan", body: "# First plan\n\nWords." } });
  artifact = (await owner.client.call("draft-publish", { params: { id: draft.id } })).artifact_id;
});
test.afterAll(async () => server?.stop());

// Requests must reach page.route.
test.use({ serviceWorkers: "block" });
test.beforeEach(({ context }) => context.addCookies([{ name: sessionCookie, value: token, url: server.url }]));

/** Loses the first request to this path, and only that one. Returns how many there were. */
async function loseFirst(page: Page, path: string): Promise<() => number> {
  let asked = 0;
  await page.route(
    (url) => url.pathname === path,
    (r) => (++asked === 1 ? r.abort("connectionrefused") : r.continue()),
  );
  return () => asked;
}

test("the library shows by itself when only its first read was lost", async ({ page }) => {
  const asked = await loseFirst(page, "/api/v1/library");
  await page.goto(server.url);
  await expect(page.getByRole("link", { name: "First plan" }).first()).toBeVisible();
  await expect(page.getByText(/Can't reach the/)).toHaveCount(0);
  expect(asked()).toBe(2);
});

test("an artifact shows by itself when only its first read was lost", async ({ page }) => {
  await loseFirst(page, `/api/v1/threads/${artifact}`);
  await page.goto(`${server.url}/a/${artifact}`);
  await expect(page.getByText("Words.", { exact: true })).toBeVisible();
});

test("a first artifact read that times out after the stream opened recovers without a change", async ({ page }) => {
  await page.clock.install();
  const connected = page.waitForResponse((response) => new URL(response.url()).pathname === "/api/v1/events/stream");
  await page.goto(server.url);
  await connected;
  const row = page.getByRole("link", { name: "First plan" }).first();
  await expect(row).toBeVisible();
  await page.clock.runFor(1000);
  let asked = 0;
  const path = `/api/v1/threads/${artifact}`;
  await page.route(
    (url) => url.pathname === path,
    (route) => {
      // Leave the first request unanswered until the client gives up on it.
      if (++asked > 1) return route.continue();
    },
  );
  await row.click();
  await expect.poll(() => asked).toBe(1);
  await page.clock.fastForward(30_000);
  const away = page.getByRole("status").filter({ hasText: "Cadenza keeps trying" });
  await expect(away).toBeVisible();
  await page.clock.fastForward(2000);
  await expect(page.getByText("Words.", { exact: true })).toBeVisible();
  await expect(away).toBeHidden();
  await page.clock.fastForward(30_000);
  expect(asked).toBe(2);
});
