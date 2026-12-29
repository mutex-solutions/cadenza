import { expect, test, type Page, type Route } from "@playwright/test";
import { sessionCookie, signInOwner } from "../src/owner.ts";
import { startServer, type OwnServer } from "../src/server.ts";

// A first visit on which the app's own script or stylesheet is lost. Then nothing of the app runs or looks right, and
// public/start.js alone gets the file again and says what is wrong. Each engine remembers a failed file in its own way,
// so this runs in Chromium, Firefox and WebKit.

let server: OwnServer;
let token: string;

test.beforeAll(async () => {
  server = await startServer();
  const owner = await signInOwner(server.url);
  token = owner.token;
  const draft = await owner.client.call("draft-save", { body: { title: "First plan", body: "# First plan\n\nWords." } });
  await owner.client.call("draft-publish", { params: { id: draft.id } });
});
test.afterAll(async () => server?.stop());

// Requests must reach page.route, and a browser that was here before would have the files.
test.use({ serviceWorkers: "block" });
test.beforeEach(({ context }) => context.addCookies([{ name: sessionCookie, value: token, url: server.url }]));

const SCRIPT = /\/assets\/index-[^/]*\.js$/;
const STYLE = /\/assets\/index-[^/]*\.css$/;
const MISSING = "A part of the app didn't load.";
const AWAY = "Can't reach the server. Cadenza keeps trying.";
const row = (page: Page) => page.getByRole("link", { name: "First plan" }).first();
const said = (page: Page) => page.getByRole("alert");
const styled = (page: Page) => page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue("--bg") !== "");
const errorPage = (r: Route) =>
  r.fulfill({
    status: 200,
    contentType: "text/html; charset=utf-8",
    headers: { "cache-control": "max-age=600" },
    body: "<h1>Back soon</h1>",
  });

/** Counts the times the page itself is asked for. */
function pageLoads(page: Page): () => number {
  let n = 0;
  page.on("request", (r) => {
    if (r.isNavigationRequest() && r.frame() === page.mainFrame()) n++;
  });
  return () => n;
}

/** Remembers whether the page ever said something. */
const listen = (page: Page) =>
  page.addInitScript(() => {
    new MutationObserver(() => {
      if (document.querySelector("body > [role=alert]")) document.documentElement.dataset.said = "yes";
    }).observe(document, { childList: true, subtree: true });
  });
const everSaid = (page: Page) => page.evaluate(() => document.documentElement.dataset.said === "yes");

for (const [what, file] of [
  ["script", SCRIPT],
  ["stylesheet", STYLE],
] as const)
  for (const [how, lose] of [
    ["is lost", (r: Route) => r.abort("connectionreset")],
    ["comes as an error page", errorPage],
  ] as const)
    test(`the app opens by itself, without a word, when its ${what} ${how} once`, async ({ page }) => {
      await listen(page);
      let times = 0;
      await page.route(file, (r) => (times++ ? r.continue() : lose(r)));
      await page.goto(server.url);
      await expect(row(page)).toBeVisible({ timeout: 15_000 });
      await expect.poll(() => styled(page), { timeout: 15_000 }).toBe(true);
      expect(times).toBeGreaterThan(1);
      expect(await everSaid(page)).toBe(false);
    });

for (const [how, lose] of [
  ["is lost", (r: Route) => r.abort("connectionreset")],
  ["comes as an error page", errorPage],
  ["is gone", (r: Route) => r.fulfill({ status: 404, body: "404 page not found" })],
] as const)
  test(`a page whose script ${how} every time says so, and opens once it is there`, async ({ page }) => {
    const loads = pageLoads(page);
    let gone = true;
    await page.route(SCRIPT, (r) => (gone ? lose(r) : r.continue()));
    await page.goto(server.url);
    await expect(said(page)).toContainText(MISSING, { timeout: 15_000 });
    expect(loads()).toBe(1);
    gone = false;
    await expect(row(page)).toBeVisible({ timeout: 20_000 });
    await expect(said(page)).toHaveCount(0);
  });

test("the button loads the page anew", async ({ page }) => {
  let gone = true;
  await page.route(SCRIPT, (r) => (gone ? r.abort("connectionreset") : r.continue()));
  await page.goto(server.url);
  const button = said(page).getByRole("button", { name: "Reload" });
  await expect(button).toBeVisible({ timeout: 15_000 });
  const loads = pageLoads(page);
  gone = false;
  await button.click();
  await expect(row(page)).toBeVisible({ timeout: 15_000 });
  expect(loads()).toBe(1);
});

test("an app without its stylesheet says so, keeps what is typed, and looks right once it is there", async ({ page }) => {
  const loads = pageLoads(page);
  let gone = true;
  await page.route(STYLE, (r) => (gone ? r.abort("connectionreset") : r.continue()));
  await page.goto(server.url);
  await expect(said(page)).toContainText(MISSING, { timeout: 15_000 });
  const search = page.getByRole("searchbox", { name: "Find an artifact" });
  await search.fill("plan");
  gone = false;
  await expect.poll(() => styled(page), { timeout: 20_000 }).toBe(true);
  await expect(said(page)).toHaveCount(0);
  await expect(search).toHaveValue("plan");
  expect(loads()).toBe(1);
});

test("the message waits while the script is only slow", async ({ page }) => {
  let send = () => {};
  const sent = new Promise<void>((done) => (send = done));
  await listen(page);
  await page.route(SCRIPT, (r) => sent.then(() => r.continue()));
  await page.goto(server.url, { waitUntil: "commit" });
  await expect.poll(() => page.evaluate(() => document.readyState)).not.toBe("loading");
  // Longer than a lost script takes to be spoken of.
  await page.waitForTimeout(6_000);
  expect(await everSaid(page)).toBe(false);
  send();
  await expect(row(page)).toBeVisible({ timeout: 15_000 });
  expect(await everSaid(page)).toBe(false);
});

for (const [how, bypassCSP] of [
  ["refused", false],
  ["taken", true],
] as const)
  test.describe(`a stylesheet and a script from elsewhere, ${how}`, () => {
    test.use({ bypassCSP });

    test("are not the app's: nothing is asked and nothing is said", async ({ page }) => {
      // As a browser add-on adds them: before anything of the page is read.
      await page.addInitScript(() => {
        const add = () => {
          if (!document.documentElement || document.querySelector("[data-elsewhere]")) return;
          const style = Object.assign(document.createElement("link"), { rel: "stylesheet", href: "http://elsewhere.test/own.css" });
          const script = Object.assign(document.createElement("script"), { type: "module", src: "http://elsewhere.test/own.js" });
          style.dataset.elsewhere = "";
          document.documentElement.append(style, script);
        };
        new MutationObserver(add).observe(document, { childList: true });
        add();
      });
      await page.route("http://elsewhere.test/**", (r) =>
        r.fulfill({
          contentType: r.request().url().endsWith(".css") ? "text/css" : "text/javascript",
          headers: { "access-control-allow-origin": "*" },
          body: "",
        }),
      );
      // The first thing a page does about a lost file is to ask for itself.
      let asked = 0;
      page.on("request", (r) => {
        if (r.url() === `${server.url}/` && !r.isNavigationRequest()) asked++;
      });
      await page.goto(server.url);
      await expect(row(page)).toBeVisible({ timeout: 15_000 });
      expect(await page.locator("[data-elsewhere]").count()).toBe(1);
      expect(asked).toBe(0);
      await expect(said(page)).toHaveCount(0);
    });
  });

test.describe("a page from before an upgrade, whose script is gone", () => {
  /** The page as an older build sent it: `times` times, then the server's own. */
  async function oldPage(page: Page, times: number) {
    let n = 0;
    await page.route(`${server.url}/`, async (r) => {
      if (!r.request().isNavigationRequest() || n++ >= times) return r.continue();
      const res = await r.fetch();
      await r.fulfill({ response: res, body: (await res.text()).replace(/assets\/index-[^"]+\.js/, "assets/index-before.js") });
    });
  }

  test("reloads by itself, once, and opens", async ({ page }) => {
    const loads = pageLoads(page);
    await oldPage(page, 1);
    await page.goto(server.url);
    await expect(row(page)).toBeVisible({ timeout: 15_000 });
    expect(loads()).toBe(2);
  });

  test("never reloads in a circle", async ({ page }) => {
    const loads = pageLoads(page);
    await oldPage(page, Infinity);
    await page.goto(server.url);
    await expect(said(page)).toContainText("Part of Cadenza needs a reload.", { timeout: 15_000 });
    // Time for two more tries.
    await page.waitForTimeout(4_000);
    expect(loads()).toBe(2);
  });
});

for (const colorScheme of ["light", "dark"] as const)
  for (const without of ["the script", "the script and the stylesheet"] as const)
    test(`without ${without} the message is readable at 200% text on a narrow ${colorScheme} screen`, async ({ page }) => {
      await page.emulateMedia({ colorScheme });
      await page.setViewportSize({ width: 320, height: 568 });
      await page.route(SCRIPT, (r) => r.abort("connectionreset"));
      if (without !== "the script") await page.route(STYLE, (r) => r.abort("connectionreset"));
      await page.goto(server.url);
      await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
      await expect(said(page)).toBeVisible({ timeout: 15_000 });
      const look = await said(page).evaluate((box) => {
        const light = (color: string) => {
          const [r, g, b] = (color.match(/[\d.]+/g) ?? []).map(Number);
          return (r! + g! + b!) / 765;
        };
        const parts = [box, box.querySelector("button")!];
        return {
          size: parseFloat(getComputedStyle(box).fontSize),
          wide: document.documentElement.scrollWidth,
          bottom: box.querySelector("button")!.getBoundingClientRect().bottom,
          contrast: parts.map((el) => Math.abs(light(getComputedStyle(el).color) - light(getComputedStyle(el).backgroundColor))),
          dark: light(getComputedStyle(box).backgroundColor) < 0.5,
        };
      });
      expect(look.size).toBe(32);
      expect(look.wide).toBeLessThanOrEqual(320);
      expect(look.bottom).toBeLessThanOrEqual(568);
      for (const c of look.contrast) expect(c).toBeGreaterThan(0.7);
      expect(look.dark).toBe(colorScheme === "dark");
    });

test.describe("the installed app", () => {
  test.use({ serviceWorkers: "allow" });

  test("says so when its page is kept but its script isn't and the server is away, then opens", async ({ page, browserName }) => {
    test.skip(browserName !== "chromium", "only Chromium lets a test empty the browser's own cache");
    await page.goto(server.url);
    await expect(row(page)).toBeVisible();
    await page.waitForFunction(() => !!navigator.serviceWorker.controller);
    await page.reload();
    await expect(row(page)).toBeVisible();
    await page.evaluate(async () => {
      for (const name of await caches.keys()) {
        const cache = await caches.open(name);
        for (const req of await cache.keys()) if (/\/assets\/index-[^/]*\.js$/.test(req.url)) await cache.delete(req);
      }
    });
    await (await page.context().newCDPSession(page)).send("Network.clearBrowserCache");
    await server.outage(async () => {
      await page.goto(server.url);
      await expect(said(page)).toContainText(AWAY, { timeout: 15_000 });
    });
    await expect(row(page)).toBeVisible({ timeout: 20_000 });
    await expect(said(page)).toHaveCount(0);
  });
});
