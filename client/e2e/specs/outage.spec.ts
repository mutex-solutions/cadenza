import { expect, test, type Page } from "@playwright/test";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { startServer, type OwnServer } from "../src/server.ts";

// The reading screen's scripts load when someone first opens an artifact. With the server down they can't, and each
// engine remembers a failed script in its own way, so this runs in Chromium and WebKit against a server that stops.

let server: OwnServer;
let token: string;

test.beforeAll(async () => {
  server = await startServer();
  const owner = await signInOwner(server.url);
  token = owner.token;
  for (const title of ["First plan", "Second plan"]) {
    const draft = await owner.client.call("draft-save", { body: { title, body: `# ${title}\n\nWords of the ${title}.` } });
    await owner.client.call("draft-publish", { params: { id: draft.id } });
  }
});

test.afterAll(async () => server?.stop());

const link = (page: Page, title: string) => page.getByRole("link", { name: title }).first();
const words = (page: Page, title: string) => page.getByText(`Words of the ${title}.`);
const failed = (page: Page) => page.getByText("This page didn't load.");

/** Opens the library signed in, once the service worker runs the page, as on any later visit. */
async function library(page: Page): Promise<void> {
  await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
  await page.goto(server.url);
  await expect(link(page, "First plan")).toBeVisible();
  await page.waitForFunction(() => !!navigator.serviceWorker.controller);
}

/** Counts the times the page itself is asked for from now on. */
function pageLoads(page: Page): () => number {
  let n = 0;
  page.on("request", (r) => {
    if (r.isNavigationRequest() && r.frame() === page.mainFrame()) n++;
  });
  return () => n;
}

test("the first artifact opened while the server is down loads by itself when it is back", async ({ page }) => {
  await library(page);
  await server.outage(async () => {
    await link(page, "First plan").click();
    await expect(failed(page)).toBeVisible();
  });
  await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
  await expect(failed(page)).toBeHidden();
});

test("what is typed next to a screen that waits for the server stays", async ({ page }) => {
  await library(page);
  const loads = pageLoads(page);
  const search = page.getByRole("searchbox", { name: "Find an artifact" });
  await server.outage(async () => {
    await link(page, "First plan").click();
    await expect(failed(page)).toBeVisible();
    await search.fill("half a tho", { timeout: 5_000 });
  });
  await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
  await expect(search).toHaveValue("half a tho");
  expect(loads()).toBe(0);
});

test.describe("after a new deploy", () => {
  // Requests must reach page.route, not the service worker.
  test.use({ serviceWorkers: "block" });

  test("a screen whose old file is gone reloads the page once and opens", async ({ page }) => {
    await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
    await page.goto(server.url);
    await expect(link(page, "First plan")).toBeVisible();
    const loads = pageLoads(page);
    // The page still runs the old build: the server has another entry script, and no longer the reading screen's file.
    await page.route("**/assets/ArtifactPage*", (r) => (loads() ? r.continue() : r.fulfill({ status: 404 })));
    await page.route(`${server.url}/`, async (r) => {
      const res = await r.fetch();
      await r.fulfill({ response: res, body: (await res.text()).replace(/assets\/index-[^"]+\.js/, "assets/index-next.js") });
    });
    await link(page, "First plan").click();
    await expect(words(page, "First plan")).toBeVisible();
    expect(loads()).toBe(1);
  });
});
