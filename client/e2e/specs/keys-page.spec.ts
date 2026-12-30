// The page where keys are typed, in a real browser: what it may load and call, how it is entered and left, and what the
// service worker has to do with it.
import { gitHub, KeyStub, stubPlace } from "@cadenza/key-card/test/stub";
import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import { openKeys, serveKeys } from "../src/keys.ts";

const KEY = ["marker", "key", "4c1b", "zq"].join("-");

type Marked = { refused?: string[]; changed?: number; earlier?: number };
/** Every page keeps what its policy refused. */
const watch = (page: Page) =>
  page.addInitScript(() => {
    const refused: string[] = ((window as Marked).refused = []);
    document.addEventListener("securitypolicyviolation", (e) => refused.push(`${e.effectiveDirective} ${e.blockedURI}`));
  });
const refused = (page: Page) => page.evaluate(() => (window as Marked).refused);

async function compare(page: Page, machine: string) {
  await openKeys(page, machine);
  await page.getByRole("button", { name: "Compare" }).click();
  await page.getByRole("button", { name: "They match" }).click();
  await expect(page.getByText("Its agents can ask you for keys.")).toBeVisible();
}

// A reload can still be fetching a file when the last assertion passes.
// Closing the context disposes the response while the route is reading it.
async function finishFiles(page: Page) {
  await page.unrouteAll({ behavior: "wait" });
}

test.describe("without the service worker", () => {
  test.use({ serviceWorkers: "block" });

  test("the page is loaded anew on the way in and out, and needs nothing that its policy refuses", async ({ page, cadenza }) => {
    const stub = new KeyStub();
    const { machine } = stub.computer();
    const row = stub.ask(gitHub);
    await watch(page);
    const trail = await serveKeys(page, cadenza, stub);
    await compare(page, machine);
    const mark = () => page.evaluate(() => void ((window as Marked).earlier = 1));
    const earlier = () => page.evaluate(() => (window as Marked).earlier);

    await page.goto(`${stubPlace.server}/settings`);
    await mark();
    await page.getByRole("link", { name: /^Keys for agents/ }).click();
    await expect(page.getByRole("radiogroup", { name: "Show" })).toBeVisible();
    expect(await earlier()).toBeUndefined();
    await mark();
    await page.getByRole("radio", { name: "Computers" }).click();
    await expect(page.getByRole("link", { name: /Studio/ })).toBeVisible();
    await page.getByRole("radio", { name: "Requests" }).click();
    await page.getByRole("link", { name: /github/ }).click();
    // Each field can be written to once it is touched itself.
    await page.getByRole("textbox", { name: /^Username/ }).click();
    await page.getByRole("textbox", { name: /^Username/ }).fill("mai");
    await page.getByRole("textbox", { name: "Password" }).click();
    await page.getByRole("textbox", { name: "Password" }).fill(KEY);
    await page.getByRole("button", { name: "Fill in and submit" }).click();
    await expect(page.locator("form.key-give")).toHaveCount(0);
    // Inside it stays one page.
    expect(await earlier()).toBe(1);
    expect(stub.sent.at(-1)?.path).toBe(`/api/v1/key-requests/${row.id}/answer`);

    const without = await page
      .locator("script[src], link[rel=stylesheet], link[rel=modulepreload]")
      .evaluateAll((all) => all.filter((e) => !e.getAttribute("integrity")).map((e) => e.outerHTML));
    expect(without).toEqual([]);
    const unlisted = await page.evaluate(() => {
      const { integrity } = JSON.parse(document.querySelector("script[type=importmap]")!.textContent) as { integrity: object };
      const loaded = performance.getEntriesByType("resource").map(({ name }) => new URL(name).pathname);
      return loaded.filter((file) => /^\/assets\/.*\.(js|css)$/.test(file) && !(file in integrity));
    });
    expect(unlisted).toEqual([]);
    expect(await page.locator("link[rel=stylesheet][href*=settings]").count()).toBe(1);
    // Each once, under the address that no other page loads it from.
    const styles = await page
      .locator("link[rel=stylesheet]")
      .evaluateAll((all) => all.map((e) => new URL((e as HTMLLinkElement).href)).map(({ pathname, search }) => ({ pathname, search })));
    expect(styles.filter(({ search }) => search !== "?keys")).toEqual([]);
    expect(new Set(styles.map(({ pathname }) => pathname)).size).toBe(styles.length);
    expect(await refused(page)).toEqual([]);
    expect(await page.evaluate(() => "cadenzaConfig" in window)).toBe(true);
    expect(trail.filter((line) => /Content Security|integrity|Trusted/.test(line))).toEqual([]);

    await page.getByRole("link", { name: /^Notifications/ }).click();
    await expect(page.getByRole("heading", { name: "Notifications", exact: true }).first()).toBeVisible();
    expect(await earlier()).toBeUndefined();
    expect(await page.locator("meta[name=cadenza-page]").count()).toBe(0);
  });

  test("it runs, calls, frames and sends nothing else", async ({ page, cadenza, browserName }) => {
    const stub = new KeyStub();
    stub.computer();
    await watch(page);
    await serveKeys(page, cadenza, stub);
    await openKeys(page);
    await expect(page.getByText("No key is in use.")).toBeVisible();
    const outcome = await page.evaluate(async () => {
      const add = <K extends keyof HTMLElementTagNameMap>(name: K, set: (e: HTMLElementTagNameMap[K]) => void) => {
        const e = document.createElement(name);
        set(e);
        document.body.append(e);
        return e;
      };
      const tried = async (what: () => unknown) => {
        try {
          await what();
          return "went through";
        } catch {
          return "refused";
        }
      };
      const elsewhere = await tried(() => fetch("https://elsewhere.example/"));
      const markup = {
        markup: await tried(() => (document.createElement("p").innerHTML = "<b>x</b>")),
        script: await tried(() => add("script", (e) => (e.text = "window.changed = 1"))),
      };
      await tried(() => add("script", (e) => e.append("window.changed = 1")));
      await tried(() => add("iframe", (e) => (e.src = "/")));
      await tried(() => add("img", (e) => (e.src = "https://elsewhere.example/x.png")));
      await tried(() => add("form", (e) => ((e.action = "/"), (e.method = "post"))).submit());
      await tried(() => add("style", (e) => e.append("body{color:red}")));
      await new Promise((done) => setTimeout(done, 300));
      return { elsewhere, markup, changed: (window as Marked).changed };
    });
    expect(outcome.elsewhere).toBe("refused");
    expect(outcome.changed).toBeUndefined();
    const said = (await refused(page))!.map((line) => line.split(" ")[0]);
    expect(said).toEqual(expect.arrayContaining(["connect-src", "frame-src", "img-src", "form-action", "style-src-elem"]));
    // Not every browser knows this one yet.
    if (browserName === "chromium") expect(outcome.markup).toEqual({ markup: "refused", script: "refused" });
  });

  test("a last file can be read before the page is put away", async ({ page, cadenza }) => {
    let fetched!: () => void;
    let release!: () => void;
    const ready = new Promise<void>((resolve) => (fetched = resolve));
    const held = new Promise<void>((resolve) => (release = resolve));
    let read = false;
    await page.route("**/config.js", async (route) => {
      const response = await route.fetch();
      fetched();
      await held;
      await response.text();
      read = true;
      await route.fulfill({ response });
    });
    const loading = page.goto(`${cadenza.server.url}/config.js`);
    await ready;
    const finishing = finishFiles(page);
    release();
    await finishing;
    expect.soft(read).toBe(true);
    await loading;
  });

  for (const [what, file] of [
    ["script", /\/assets\/KeySettings-[\w-]+\.js$/],
    ["script of both pages", /\/assets\/SettingsPage-[\w-]+\.js$/],
    ["style", /\/assets\/settings-[\w-]+\.css(\?|$)/],
    ["first style", /\/assets\/index-[\w-]+\.css(\?|$)/],
    ["first script", /\/assets\/index-[\w-]+\.js$/],
    ["script of the server's", /\/config\.js$/],
  ] as const)
    test(`a ${what} that was changed on its way doesn't run there`, async ({ page, cadenza }) => {
      const stub = new KeyStub();
      stub.computer();
      await serveKeys(page, cadenza, stub);
      const css = file.source.includes("css");
      let changed = 0;
      await page.route(file, async (route) => {
        const { pathname } = new URL(route.request().url());
        const { host } = new URL(cadenza.server.url);
        const response = await route.fetch({ url: cadenza.server.url + pathname, headers: { ...route.request().headers(), host } });
        expect(response.status()).toBe(200);
        changed++;
        const headers = { "content-type": response.headers()["content-type"]! };
        await route.fulfill({ headers, body: `${await response.text()}\n${css ? "body{--changed:1}" : ";window.changed=1;"}` });
      });
      const state = () => page.evaluate(() => [(window as Marked).changed, getComputedStyle(document.body).getPropertyValue("--changed")]);
      // The same change does run on a page without hashes.
      if (what !== "script") {
        await page.goto(`${stubPlace.server}/settings/notifications`);
        await expect.poll(state).toEqual(css ? [undefined, "1"] : [1, ""]);
        changed = 0;
      }
      await openKeys(page);
      if (what === "script") await expect.poll(() => changed).toBeGreaterThan(0);
      await page.waitForTimeout(500);
      // The app loads its page once more when a file didn't come. A look that falls into that moment is taken again.
      await expect(async () => expect(await state()).toEqual([undefined, ""])).toPass({ timeout: 10_000 });
      // Without its first style, or what the server adds, the app still works.
      const works = what === "first style" || what === "script of the server's";
      await expect(page.getByRole("radiogroup", { name: "Show" })).toHaveCount(works ? 1 : 0);
      await page.goto("about:blank");
      await finishFiles(page);
    });

  test("what was emptied doesn't come back by Undo", async ({ page, cadenza }) => {
    const stub = new KeyStub();
    const { machine } = stub.computer();
    const row = stub.ask();
    await serveKeys(page, cadenza, stub);
    await compare(page, machine);
    await openKeys(page, row.id);
    const field = page.getByRole("textbox", { name: "Key" });
    await field.click();
    await page.keyboard.type(KEY);
    await page.keyboard.press("ControlOrMeta+z");
    await page.keyboard.press("ControlOrMeta+Shift+z");
    await field.fill(KEY);
    for (const how of ["typed", "deleted by hand"]) {
      if (how !== "typed") {
        await field.click();
        await page.keyboard.type(KEY);
        await page.keyboard.press("ControlOrMeta+a");
        await page.keyboard.press("Delete");
      }
      await page.evaluate(() => window.dispatchEvent(new Event("pagehide")));
      await expect(field).toHaveValue("");
      for (const keys of ["ControlOrMeta+z", "ControlOrMeta+z", "ControlOrMeta+Shift+z"]) {
        await field.click();
        await page.keyboard.press(keys);
        await expect(field, how).toHaveValue("");
      }
    }
  });
});

test("signed out, it sends the person to the sign-in page, which has the app's policy", async ({ browser, cadenza }) => {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(`${cadenza.server.url}/settings/agent-keys/kr_1`);
  await page.waitForURL(/\/signin\?return=%2Fsettings%2Fagent-keys%2Fkr_1$/);
  expect(await page.locator("meta[name=cadenza-page]").count()).toBe(0);
  await context.close();
});

test("the service worker gives it no kept page and no kept script", async ({ page, cadenza, browserName }) => {
  test.skip(browserName !== "chromium", "only here a test can look into what the service worker keeps");
  const { url } = cadenza.server;
  await page.goto(url);
  await page.waitForFunction(() => !!navigator.serviceWorker.controller);
  await page.reload();
  await page.waitForLoadState("networkidle");
  /** What is kept is changed, as another page of this address could. */
  const kept = await page.evaluate(async () => {
    const cache = await caches.open("cadenza-shell-v2");
    const scripts = (await cache.keys()).filter(({ url }) => url.endsWith(".js"));
    for (const request of scripts) {
      const text = await (await cache.match(request))!.text();
      await cache.put(request, new Response(`${text}\n;window.changed=1;`, { headers: { "content-type": "text/javascript" } }));
    }
    return scripts.length;
  });
  expect(kept).toBeGreaterThan(1);
  // Each in a tab of its own: a tab has the scripts it ran before in its memory.
  const visit = async (path: string) => {
    const tab = await page.context().newPage();
    const response = (await tab.goto(url + path))!;
    return { tab, response, changed: await tab.evaluate(() => (window as Marked).changed) };
  };
  expect((await visit("/settings/notifications")).changed).toBe(1);

  const { tab, response, changed } = await visit("/settings/agent-keys");
  expect([response.fromServiceWorker(), response.headers()["cache-control"]]).toEqual([false, "no-store"]);
  await expect(tab.getByText("/settings/agent-keys")).toBeVisible();
  const shell = await tab.evaluate(async () => (await (await caches.match("/"))!.text()).includes("cadenza-page"));
  expect([changed, shell]).toEqual([undefined, false]);

  await page.context().setOffline(true);
  await expect(visit("/settings/agent-keys")).rejects.toThrow("ERR_INTERNET_DISCONNECTED");
  expect((await visit("/settings")).response.fromServiceWorker()).toBe(true);
});
