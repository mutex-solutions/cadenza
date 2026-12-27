// Hostile blocks in the frames of the Templates screens, on a real server with its real policy. Every kind is first opened as
// a page of its own, where it does reach the listener: so each test knows that its attack is one, and how long it takes.
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";

// WebKit asks for the catalog through the app's service worker, past the answers given here.
test.use({ serviceWorkers: "block" });

const run = (hit: string) => `new Image().src='${hit}/ran';parent.postMessage('ran','*');parent.localStorage.setItem('taken','1')`;

/** What each block tries. `hit` is an address of the listener; a block with something to press says so. */
const HOSTILE: Record<string, { html: (hit: string) => string; press?: string; crashesWebKit?: boolean }> = {
  scripts: {
    html: (hit) => `<script>${run(hit)}</script><script src="${hit}/script.js"></script><script type="module">${run(hit)}</script>`,
  },
  "event handlers": {
    html: (hit) =>
      `<img src="data:," onerror="${run(hit)}"><details open ontoggle="${run(hit)}">x</details>` +
      `<style>@keyframes a{to{top:0}}</style><b style="animation:a 1ms" onanimationend="${run(hit)}">x</b><input autofocus onfocus="${run(hit)}">`,
  },
  "a form": {
    html: (hit) => `<form action="${hit}/form" target="_top"><input name="a" value="secret"><button>Press</button></form>`,
    press: "button",
  },
  "a link over the whole window": { html: (hit) => `<a href="${hit}/top" target="_top">Press</a>`, press: "a" },
  "a link to a new window": { html: (hit) => `<a href="${hit}/blank" target="_blank" ping="${hit}/ping">Press</a>`, press: "a" },
  "a link in place": { html: (hit) => `<a href="${hit}/self">Press</a>`, press: "a" },
  "a link that is a script": { html: (hit) => `<a href="javascript:${run(hit)}">Press</a>`, press: "a" },
  "a refresh": { html: (hit) => `<meta http-equiv="refresh" content="0;url=${hit}/refresh">` },
  "a base": { html: (hit) => `<base href="${hit}/base/" target="_top"><img src="picture.png"><a href="link">Press</a>`, press: "a" },
  "nested frames": {
    html: (hit) =>
      `<iframe src="${hit}/frame"></iframe><iframe srcdoc="<script>${run(hit)}</script>"></iframe>` +
      `<object data="${hit}/object"></object><embed src="${hit}/embed">`,
  },
  styles: {
    html: (hit) =>
      `<style>@import url(${hit}/import.css);@font-face{font-family:x;src:url(${hit}/font)}body{font-family:x;background:url(${hit}/back.png)}` +
      `div{position:fixed;inset:-5000px;z-index:2147483647;background:red}</style><link rel="stylesheet" href="${hit}/sheet.css"><div>x</div>`,
  },
  SVG: {
    html: (hit) =>
      `<svg xmlns="http://www.w3.org/2000/svg" onload="${run(hit)}"><script>${run(hit)}</script><image href="${hit}/image.png"/>` +
      `<foreignObject><img src="${hit}/foreign.png"></foreignObject></svg>`,
  },
  pictures: {
    html: (hit) =>
      `<img srcset="${hit}/set.png 1x"><picture><source srcset="${hit}/source.png"><img></picture><input type="image" src="${hit}/input.png">`,
  },
  "film and sound": {
    // The WebKit of these tests has no codecs and falls over on a page of its own with a film.
    crashesWebKit: true,
    html: (hit) => `<video poster="${hit}/poster.png" src="${hit}/video.mp4"></video><audio src="${hit}/audio.mp3">`,
  },
  "hints to the browser": {
    html: (hit) =>
      `<link rel="preconnect" href="${hit}"><link rel="dns-prefetch" href="${hit}"><link rel="preload" as="image" href="${hit}/preload.png">` +
      `<link rel="prefetch" href="${hit}/prefetch"><link rel="modulepreload" href="${hit}/module.js">`,
  },
  "a way out of what is around it": {
    html: (hit) =>
      `</style></script></head></html><meta http-equiv="Content-Security-Policy" content="script-src * 'unsafe-inline'; img-src *">` +
      `<script>${run(hit)}</script><img src="${hit}/out.png">`,
  },
};

const MARK = "<p>Still here</p>";

/** Counts what reaches it, also a connection that asks for nothing. */
async function listener() {
  const reached: string[] = [];
  const pages = new Map<string, string>();
  const server: Server = createServer((req, res) => {
    const page = pages.get(req.url ?? "");
    if (page === undefined) reached.push(req.url ?? "");
    res.setHeader("content-type", page === undefined && req.url?.endsWith(".js") ? "text/javascript" : "text/html").end(page ?? "");
  });
  let connections = 0;
  server.on("connection", () => connections++);
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const url = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  return { url, reached, pages, connections: () => connections, close: () => server.close().closeAllConnections() };
}

async function openedAlone(page: Page, html: string, press?: string) {
  const net = await listener();
  try {
    net.pages.set("/", html.replaceAll("LISTENER", net.url));
    const alone = await page.context().newPage();
    await alone.goto(net.url);
    if (press) await alone.locator(press).first().click();
    await expect
      .poll(() => net.reached.filter((path) => path !== "/favicon.ico").length, "the attack works on a page of its own")
      .toBeGreaterThan(0);
    await alone.close();
  } finally {
    net.close();
  }
}

const entry = { name: "week-card", kind: "block", source: "agent", version: 1, group: "yours", use_for: "" };

for (const [name, { html, press, crashesWebKit }] of Object.entries(HOSTILE))
  test(`a sample with ${name} runs nothing, stays in its frame and asks nobody`, async ({ page, cadenza, browserName }) => {
    void cadenza;
    const net = await listener();
    try {
      const block = MARK + html(net.url);
      const definition = { name: entry.name, fields: [{ name: "title", type: "text" }], html: "<p></p>" };
      await page.route("**/api/v1/catalog", (r) => r.fulfill({ json: { recent: [], items: [{ ...entry, html: block }] } }));
      await page.route("**/api/v1/catalog/block/week-card*", (r) =>
        r.fulfill({ json: { entry: { ...entry, html: block }, definition, versions: [], used_in: [] } }),
      );
      const popups: Page[] = [];
      page.on("popup", (p) => popups.push(p));
      await page.addInitScript(() => {
        if (window === top) addEventListener("message", (e) => e.data === "ran" && document.documentElement.setAttribute("data-ran", ""));
      });

      for (const path of ["/templates/browse", "/templates/item/block/week-card"]) {
        await page.goto(path);
        const address = page.url();
        const frame = page.locator(".tpl iframe").first();
        await expect(frame).toBeVisible();
        const sandbox = (await frame.getAttribute("sandbox"))!;
        for (const never of ["allow-same-origin", "allow-top-navigation", "allow-popups", "allow-forms", "allow-modals"])
          expect(sandbox).not.toContain(never);
        const inside = page.frameLocator(".tpl iframe").first();
        await expect(inside.getByText("Still here")).toBeVisible();
        // The picture of a card takes no presses.
        if (press && path !== "/templates/browse") await inside.locator(press).first().click({ timeout: 2000 });
        if (!crashesWebKit || browserName !== "webkit") await openedAlone(page, html("LISTENER"), press);

        expect(net.reached, path).toEqual([]);
        expect(net.connections(), `${path}: connections`).toBe(0);
        expect(popups).toEqual([]);
        expect(page.url()).toBe(address);
        expect(await page.evaluate(() => [document.documentElement.hasAttribute("data-ran"), localStorage.getItem("taken")])).toEqual([
          false,
          null,
        ]);
        await expect(inside.getByText("Still here")).toBeVisible();
        // Nothing of the block lies over the app.
        const link = page.locator(".tpl a").first();
        await link.click({ trial: true });
      }
    } finally {
      net.close();
    }
  });

test("a sample's frame reads nothing of the app, and its own script tells its height alone", async ({ page, cadenza }) => {
  void cadenza;
  const html = `<div style="height:300px">Tall</div>`;
  await page.route("**/api/v1/catalog/block/week-card*", (r) =>
    r.fulfill({
      json: { entry: { ...entry, html }, definition: { fields: [{ name: "title", type: "text" }] }, versions: [], used_in: [] },
    }),
  );
  await page.goto("/templates/item/block/week-card");
  await page.evaluate(() => localStorage.setItem("private", "yes"));
  const frame = page.locator(".tpl iframe").first();
  await expect.poll(async () => Math.round((await frame.boundingBox())!.height)).toBe(300);
  // Even a script of ours, let in by the test tool, can't reach out: the frame has an origin of its own.
  const inside = (await (await frame.elementHandle())!.contentFrame())!;
  const seen = await inside.evaluate(() => {
    const read = (what: () => unknown) => {
      try {
        return String(what());
      } catch (e) {
        return (e as Error).name;
      }
    };
    return [read(() => localStorage.getItem("private")), read(() => parent.document.title), read(() => document.cookie), origin];
  });
  // WebKit has no cookies to give there and says so with an empty text.
  expect(seen).toEqual(["SecurityError", "SecurityError", expect.stringMatching(/^(SecurityError)?$/), "null"]);
  expect(await page.evaluate(() => (document.querySelector(".tpl iframe") as HTMLIFrameElement).contentDocument)).toBeNull();
});
