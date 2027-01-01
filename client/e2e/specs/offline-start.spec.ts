import { createServer } from "node:http";
import { expect, test, type Page } from "@playwright/test";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { startServer, type OwnServer } from "../src/server.ts";

// The app opened while its server is away: the page comes from the service worker, and what it shows from what the
// browser kept. Each engine keeps both in its own way, so this runs in Chromium and WebKit.

let server: OwnServer;
let owner: Awaited<ReturnType<typeof signInOwner>>;

test.beforeEach(async ({ context }) => {
  server = await startServer();
  owner = await signInOwner(server.url);
  const draft = await owner.client.call("draft-save", { body: { title: "Saved plan", body: "# Saved plan\n\nWords of the plan." } });
  await owner.client.call("draft-publish", { params: { id: draft.id } });
  await context.addCookies([{ name: sessionCookie, value: owner.token, url: server.url }]);
});

test.afterEach(async () => server?.stop());

const row = (page: Page) => page.locator(".lib-main").getByRole("link", { name: /Saved plan/ });
const words = (page: Page) => page.getByText("Words of the plan.", { exact: true });
const notice = (page: Page) => page.locator(".lib-offline", { hasText: "Can't reach the server. Showing what was loaded before." });

/** What the browser keeps of the library. */
const kept = (page: Page) =>
  page.evaluate(
    () =>
      new Promise<unknown>((done, fail) => {
        const open = indexedDB.open("cadenza", 1);
        open.onerror = () => fail(open.error);
        open.onsuccess = () => {
          const get = open.result.transaction("kv").objectStore("kv").get("library:v1");
          get.onsuccess = () => {
            open.result.close();
            done(get.result);
          };
        };
      }),
  );

/** A visit as any later one: the service worker has the app's files, and the plan was read. */
async function visit(page: Page) {
  await page.goto(server.url);
  await expect(row(page)).toBeVisible();
  await page.waitForFunction(() => !!navigator.serviceWorker.controller);
  await page.reload();
  await row(page).click();
  await expect(words(page)).toBeVisible();
  await page.goto(server.url);
  await expect(row(page)).toBeVisible();
  await expect.poll(() => kept(page)).toBeTruthy();
}

test("the app opened while its server is away shows the saved library and artifact, and goes on when it is back", async ({ page }) => {
  await visit(page);
  await server.outage(async () => {
    await page.reload();
    await expect(row(page)).toBeVisible();
    await expect(notice(page)).toBeVisible();
    await expect(page.getByRole("heading", { name: "Share requests" })).toBeHidden();
    await row(page).click();
    await expect(words(page)).toBeVisible();
    await page.goto(server.url);
    await expect(notice(page)).toBeVisible();
  });
  await expect(notice(page)).toBeHidden({ timeout: 20_000 });
  await expect(row(page)).toBeVisible();
});

test("nothing of a person who signed out shows when the app is opened without its server", async ({ page }) => {
  await visit(page);
  await page.goto(`${server.url}/settings/server`);
  await page.getByRole("button", { name: "Sign out", exact: true }).first().click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await expect.poll(() => kept(page)).toBeUndefined();
  await server.outage(async () => {
    // Signing out drops the kept page too, so the browser's own error may show.
    await page.reload().catch(() => undefined);
    await expect(page.getByText(/Saved plan/)).toHaveCount(0);
  });
});

test("a gateway error opens the saved library instead of the proxy page", async ({ page }) => {
  await visit(page);
  await server.outage(async () => {
    const proxy = createServer((_, res) => res.writeHead(503, { "content-type": "text/html" }).end("<h1>Service unavailable</h1>"));
    await new Promise<void>((done, fail) => {
      proxy.once("error", fail);
      proxy.listen(Number(new URL(server.url).port), "127.0.0.1", done);
    });
    try {
      await page.reload();
      await expect(notice(page)).toBeVisible();
      await expect(row(page)).toBeVisible();
    } finally {
      proxy.closeAllConnections();
      await new Promise<void>((done) => proxy.close(() => done()));
    }
  });
});

test("a group expanded offline stays open while new work waits for Show", async ({ page, context }) => {
  const publish = async (title: string) => {
    const draft = await owner.client.call("draft-save", { body: { title, body: "# Xin chào" } });
    await owner.client.call("draft-publish", { params: { id: draft.id } });
  };
  for (let i = 1; i <= 6; i++) await publish(`Bài ${i}`);
  await page.goto(server.url);
  await page.waitForFunction(() => !!navigator.serviceWorker.controller);
  await page.reload();
  const more = page.getByRole("button", { name: /^Show 2 more/ });
  await expect(more).toBeVisible();
  await expect.poll(() => kept(page)).toBeTruthy();
  await server.outage(async () => {
    await page.reload();
    await expect(notice(page)).toBeVisible();
    await more.click();
    await expect(row(page)).toBeVisible();
    await context.setOffline(true);
  });
  const saved = (await row(page).elementHandle())!;
  await publish("Trở lại");
  await context.setOffline(false);
  await expect(notice(page)).toBeHidden({ timeout: 20_000 });
  await expect(page.getByRole("button", { name: /1 new (or changed )?artifact\. Show/ })).toBeVisible();
  await expect(row(page)).toBeVisible();
  expect(await row(page).evaluate((el, old) => el === old, saved)).toBe(true);
});
