import { createServer } from "node:http";
import { expect, test, type Page } from "@playwright/test";
import { Machine } from "../src/agent.ts";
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
  const machine = await Machine.pair(server.url, owner, "vm0", server.dir);
  const session = { agent: "claude-code", id: "outage", repo: "shop-web" };
  // The diagram is far enough down that it isn't drawn until someone scrolls to it.
  const steps = Array.from({ length: 60 }, (_, i) => ({ text: `Step ${i + 1}` }));
  for (const [title, mermaid] of [
    ["Flow diagram", "graph TD; A-->B"],
    ["Sequence diagram", "sequenceDiagram\n  A->>B: Hello"],
  ]) {
    const data = JSON.stringify({ goal: "Draw it", steps, diagram: { mermaid } });
    await machine.json(session, ["post", "--new", "--title", title!, "--template", "plan", "--data", data]);
  }
});

test.afterAll(async () => server?.stop());

const link = (page: Page, title: string) => page.getByRole("link", { name: title }).first();
const openRow = (page: Page, title: string) => link(page, title).click();
const words = (page: Page, title: string) => page.getByText(`Words of the ${title}.`);
const away = (page: Page) => page.getByRole("status").filter({ hasText: "Cadenza keeps trying" });
const elsewhere = (page: Page) =>
  page.getByRole("status").filter({ hasText: "Something other than Cadenza is answering at this address." });
const byHand = (page: Page) => page.getByRole("status").filter({ hasText: "Copy any unsaved text" });
const searchBox = (page: Page) => page.getByRole("searchbox", { name: "Find an artifact" });

/** Searches, and waits for the answer: it draws the rows anew, and a press on a row that goes meanwhile opens nothing. */
async function searchFor(page: Page, words: string): Promise<void> {
  await searchBox(page).fill(words);
  await expect(page.getByRole("status").filter({ hasText: `match “${words}”` })).toBeVisible();
}

/**
 * As in a browser that saves data: the artifact page's files are asked for only when somebody opens an artifact. For the
 * tests of what a screen does whose files aren't there yet.
 */
const savesData = (page: Page) =>
  page.addInitScript(() => Object.defineProperty(navigator, "connection", { value: Object.assign(new EventTarget(), { saveData: true }) }));

test.beforeEach(async ({ page }, info) => {
  if (info.tags.includes("@onuse")) await savesData(page);
});

/** Opens the library signed in, once the service worker runs the page, as on any later visit. */
async function library(page: Page): Promise<void> {
  await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
  await page.goto(server.url);
  await expect(link(page, "First plan")).toBeVisible();
  await page.waitForFunction(() => !!navigator.serviceWorker.controller);
}

/**
 * Waits until the files that load by themselves after the rows are there. WebKit remembers for as long as the page is
 * open that one of them failed, and then only a reload loads what needs it.
 */
async function lateFiles(page: Page, open: () => Promise<void>, held?: RegExp): Promise<void> {
  let asked = 0;
  let answered = 0;
  const count = (r: { url: () => string }, f: () => void) =>
    !held?.test(r.url()) && new URL(r.url()).pathname.startsWith("/assets/") && f();
  page.on("request", (r) => count(r, () => asked++));
  page.on("requestfinished", (r) => count(r, () => answered++));
  await open();
  let before = 0;
  await expect
    .poll(
      () => {
        const still = asked === before && asked === answered;
        before = asked;
        return still;
      },
      { intervals: [500], timeout: 15_000 },
    )
    .toBe(true);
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
    await openRow(page, "First plan");
    await expect(away(page)).toBeVisible();
  });
  await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
  await expect(away(page)).toBeHidden();
});

test("an artifact opened while the server is down, its page fetched before, says so and opens when it is back", async ({ page }) => {
  await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
  await lateFiles(page, async () => {
    await page.goto(server.url);
    await expect(link(page, "First plan")).toBeVisible();
  });
  const loads = pageLoads(page);
  await server.outage(async () => {
    await openRow(page, "First plan");
    await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
    await expect(away(page)).toBeVisible();
  });
  await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
  await expect(away(page)).toBeHidden();
  expect(loads()).toBe(0);
});

test("what is typed next to a screen that waits for the server stays", async ({ page }) => {
  await library(page);
  const loads = pageLoads(page);
  const search = searchBox(page);
  await server.outage(async () => {
    await openRow(page, "First plan");
    await expect(away(page)).toBeVisible();
    await search.fill("half a tho", { timeout: 5_000 });
  });
  await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
  await expect(search).toHaveValue("half a tho");
  expect(loads()).toBe(0);
});

for (const [before, drawn] of [
  ["the first diagram", undefined],
  ["a new kind of diagram", "Sequence diagram"],
]) {
  test(`${before} scrolled to while the server is down is drawn when it is back`, async ({ page }) => {
    const drawing = page.locator(".cz-diagram-canvas svg").first();
    await library(page);
    if (drawn) {
      await link(page, drawn).click();
      await page.locator(".cz-diagram").scrollIntoViewIfNeeded();
      await expect(drawing).toBeVisible({ timeout: 15_000 });
    }
    await link(page, "Flow diagram").click();
    await expect(page.getByText("Step 1", { exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { level: 1 })).toContainText("Flow diagram");
    await server.outage(async () => {
      await page.locator(".cz-diagram").scrollIntoViewIfNeeded();
      await expect(away(page)).toBeVisible();
    });
    await expect(drawing).toBeVisible({ timeout: 20_000 });
    await expect(away(page)).toBeHidden();
  });
}

test("a dialog opened while the server is down says it waits, then opens", async ({ page }) => {
  await library(page);
  await server.outage(async () => {
    await page.getByRole("button", { name: "More", exact: true }).first().click();
    await page.getByRole("menuitem", { name: /^Keys/ }).click();
    await expect(away(page)).toBeVisible();
    await expect(away(page).getByRole("button", { name: "Reload" })).toBeVisible();
  });
  await expect(page.getByRole("dialog")).toBeVisible({ timeout: 20_000 });
  await expect(away(page)).toBeHidden();
});

test("a proxy's page that answered for a script isn't kept in its place when the server is back", { tag: "@onuse" }, async ({ page }) => {
  await library(page);
  const { port } = new URL(server.url);
  await server.outage(async () => {
    // A real listener, not page.route: the service worker asks for the scripts, and it must get the proxy's page.
    const proxy = createServer((_, res) =>
      res.writeHead(200, { "content-type": "text/html; charset=utf-8" }).end("<title>Maintenance</title><h1>Back soon</h1>"),
    );
    await new Promise<void>((r) => proxy.listen(Number(port), "127.0.0.1", r));
    try {
      await openRow(page, "First plan");
      await expect(elsewhere(page)).toBeVisible();
      const kept = await page.evaluate(async () => {
        const pages: string[] = [];
        for (const name of await caches.keys()) {
          const cache = await caches.open(name);
          for (const req of await cache.keys()) {
            const type = (await cache.match(req))?.headers.get("content-type") ?? "";
            if (new URL(req.url).pathname.startsWith("/assets/") && type.startsWith("text/html")) pages.push(req.url);
          }
        }
        return pages;
      });
      expect(kept).toEqual([]);
    } finally {
      proxy.closeAllConnections();
      await new Promise((r) => proxy.close(r));
    }
  });
  await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
});

test.describe("when the late files can't be had from the start", () => {
  // Requests must reach page.route, and a browser that was here before would have the files.
  test.use({ serviceWorkers: "block" });

  test("what loads by itself after the rows waits without a word, and a menu pressed meanwhile says so and opens", async ({ page }) => {
    let gone = true;
    let refused = 0;
    // Everything but what the rows need, as when the server goes just after they show.
    await page.route(
      /\/assets\/(LibraryMenuItems|AddMenuItems|late|background|PasskeyBanner|AgentPublishNotice|registry)-[^/]*\.js$/,
      (r) => (gone ? (refused++, r.abort()) : r.continue()),
    );
    await page.route(`${server.url}/`, (r) => (gone && !r.request().isNavigationRequest() ? r.abort() : r.continue()));
    await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
    await page.goto(server.url);
    await expect(link(page, "First plan")).toBeVisible();
    await expect.poll(() => refused).toBeGreaterThan(4);
    // Time for the page to have asked whether the server is there, twice.
    await page.waitForTimeout(1_500);
    await expect(away(page)).toBeHidden();
    await page.getByRole("button", { name: "More", exact: true }).first().click();
    await expect(away(page)).toHaveText("Can't reach the server. Cadenza keeps trying.");
    gone = false;
    await expect(page.getByRole("menuitem", { name: /^Keys/ })).toBeVisible({ timeout: 20_000 });
    await expect(away(page)).toBeHidden();
  });
});

test.describe("when the server goes while the artifact page is fetched early", () => {
  // Requests must reach page.route.
  test.use({ serviceWorkers: "block" });

  test("nothing is said until somebody opens an artifact, then it says so and opens when it is back", async ({ page }) => {
    let gone = true;
    let refused = 0;
    await page.route(/\/assets\/(artifactParts|ArtifactPage)-[^/]*\.js(\?.*)?$/, (r) => (gone ? (refused++, r.abort()) : r.continue()));
    await page.route(`${server.url}/`, (r) => (gone && !r.request().isNavigationRequest() ? r.abort() : r.continue()));
    await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
    await page.goto(server.url);
    await expect(link(page, "First plan")).toBeVisible();
    await expect.poll(() => refused).toBeGreaterThan(0);
    // The library's own menus come all the same.
    await expect(page.getByRole("button", { name: "Filter" }).first()).toBeEnabled();
    await expect(away(page)).toBeHidden();
    const loads = pageLoads(page);
    await openRow(page, "First plan");
    await expect(away(page)).toBeVisible();
    gone = false;
    await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
    await expect(away(page)).toBeHidden();
    expect(loads()).toBe(0);
  });
});

test.describe("when files that a screen's own file needs can't be had", () => {
  // Requests must reach page.route.
  test.use({ serviceWorkers: "block" });

  test("it opens without a reload when they are back, and what is typed stays", { tag: "@onuse" }, async ({ page }) => {
    let gone = false;
    let refused = 0;
    await page.route(/\/assets\/(?!ArtifactPage-)[^/]*\.js(\?.*)?$/, (r) => (gone ? (refused++, r.abort()) : r.continue()));
    await page.route(`${server.url}/`, (r) => (gone && !r.request().isNavigationRequest() ? r.abort() : r.continue()));
    await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
    await lateFiles(page, async () => {
      await page.goto(server.url);
      await expect(link(page, "First plan")).toBeVisible();
    });
    const loads = pageLoads(page);
    await searchFor(page, "plan");
    gone = true;
    await openRow(page, "First plan");
    await expect(away(page)).toBeVisible();
    expect(refused).toBeGreaterThan(0);
    gone = false;
    await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
    await expect(searchBox(page)).toHaveValue("plan");
    expect(loads()).toBe(0);
  });
});

test.describe("when a part of the drawing editor can't be had", () => {
  // Requests must reach page.route.
  test.use({ serviceWorkers: "block" });

  for (const [which, parts] of [
    ["one part", /\/assets\/drawing3-/],
    ["several parts", /\/assets\/drawing[0357]-/],
    ["the file that links them", /\/assets\/drawingLinks-/],
  ] as const)
    test(`${which}: it opens without a reload when they are back, with the drawing that was open`, async ({ page }) => {
      const editor = page.locator(".draw-page");
      const board = editor.locator("canvas.interactive");
      const newDrawing = async () => {
        await page.getByRole("button", { name: "Add a note or files" }).first().click();
        await page.getByRole("menuitem", { name: "New drawing" }).click();
      };
      let gone = false;
      let refused = 0;
      await page.route(
        (url) => parts.test(url.pathname),
        (r) => (gone ? (refused++, r.abort()) : r.continue()),
      );
      await page.route(`${server.url}/`, (r) => (gone && !r.request().isNavigationRequest() ? r.abort() : r.continue()));
      await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
      await page.goto(server.url);
      await expect(link(page, "First plan")).toBeVisible();
      await newDrawing();
      const at = (await board.boundingBox())!;
      await expect(editor.locator(".excalidraw-container")).toBeFocused();
      await page.keyboard.press("r");
      await page.mouse.move(at.x + 400, at.y + 250);
      await page.mouse.down();
      await page.mouse.move(at.x + 520, at.y + 330, { steps: 4 });
      await page.mouse.up();
      await expect(editor.getByRole("button", { name: "Save", exact: true })).toHaveAttribute("aria-disabled", "false");

      page.on("dialog", (d) => void d.accept());
      await page.goto(server.url);
      await expect(link(page, "First plan")).toBeVisible();
      const loads = pageLoads(page);
      gone = true;
      await newDrawing();
      await expect(away(page)).toBeVisible();
      expect(refused).toBeGreaterThan(0);
      gone = false;
      await expect(board).toBeVisible({ timeout: 20_000 });
      await expect(editor).toContainText("You have changes that aren't saved.");
      await editor.getByRole("button", { name: "Save them" }).click();
      await expect(editor.locator(".draw-bar [role=status]")).toHaveText(/^Saved · version/);
      expect(loads()).toBe(0);
    });
});

test.describe("when a file neither comes nor fails", () => {
  // Requests must reach page.route.
  test.use({ serviceWorkers: "block" });

  /** Leaves the first request for each of these files without an answer, and the server away until back is called. */
  async function hang(page: Page, files: RegExp) {
    let gone = true;
    const held = new Set<string>();
    await page.route(files, (r) => {
      const { pathname, search } = new URL(r.request().url());
      if (search || (!gone && !held.has(pathname))) return r.continue();
      held.add(pathname);
    });
    await page.route(`${server.url}/`, (r) => (gone && !r.request().isNavigationRequest() ? r.abort() : r.continue()));
    await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
    return { held, back: () => (gone = false) };
  }

  test("Filter and Group use the original file even after its retry went silent", async ({ page }) => {
    await page.clock.install();
    let release!: () => void;
    const waiting = new Promise<void>((done) => (release = done));
    const requests: string[] = [];
    const file = /\/assets\/late-[^/]*\.js/;
    await page.route(file, async (route) => {
      requests.push(route.request().url());
      if (requests.length > 1) return;
      await waiting;
      await route.continue();
    });
    await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
    // The minute of silence starts with the last other file that arrived.
    await lateFiles(
      page,
      async () => {
        await page.goto(server.url);
        await expect.poll(() => requests.length).toBe(1);
      },
      file,
    );
    const filter = page.getByRole("button", { name: "Filter", exact: true });
    const group = page.getByRole("button", { name: /^Group by/ });
    await expect(filter).toBeDisabled();
    await expect(group).toBeDisabled();
    await page.clock.fastForward(61_000);
    await expect.poll(() => requests.length).toBe(2);
    await page.clock.fastForward(15_000);
    await expect(filter).toBeDisabled();
    release();
    await expect(filter).toBeEnabled();
    await expect(group).toBeEnabled();
  });

  test("a screen opens without a reload when the server is back, and the page stops asking for it", async ({ page }) => {
    await page.clock.install();
    const { held, back } = await hang(page, /\/assets\/ArtifactPage-[^/]*\.js/);
    await page.goto(server.url);
    await expect(link(page, "First plan")).toBeVisible();
    const loads = pageLoads(page);
    await searchFor(page, "plan");
    await openRow(page, "First plan");
    await expect(away(page)).toBeVisible();
    expect(held.size).toBe(1);
    back();
    await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
    await expect(away(page)).toBeHidden();
    await expect(searchBox(page)).toHaveValue("plan");
    let asked = 0;
    page.on("request", (r) => r.url() === `${server.url}/` && asked++);
    // Longer than the time between two questions.
    await page.clock.runFor(3_000);
    expect(asked).toBe(0);
    expect(loads()).toBe(0);
  });

  test("a menu that loads by itself says so once it is pressed, and opens", async ({ page }) => {
    const { held, back } = await hang(page, /\/assets\/LibraryMenuItems-[^/]*\.js/);
    await page.goto(server.url);
    await expect(link(page, "First plan")).toBeVisible();
    await expect.poll(() => held.size).toBe(1);
    await page.getByRole("button", { name: "More", exact: true }).first().click();
    await expect(away(page)).toHaveText("Can't reach the server. Cadenza keeps trying.");
    back();
    await expect(page.getByRole("menuitem", { name: /^Keys/ })).toBeVisible({ timeout: 20_000 });
    await expect(away(page)).toBeHidden();
  });

  test("a key pressed before the key list has come says so, and keys work when the server is back", async ({ page }) => {
    const { held, back } = await hang(page, /\/assets\/lateKeys-[^/]*\.js/);
    await page.goto(server.url);
    await expect(link(page, "First plan")).toBeVisible();
    await expect.poll(() => held.size).toBeGreaterThan(0);
    await page.keyboard.press("?");
    await expect(away(page)).toBeVisible();
    back();
    await expect(away(page)).toBeHidden({ timeout: 20_000 });
    await expect(async () => {
      await page.keyboard.press("?");
      await expect(page.getByRole("dialog")).toBeVisible({ timeout: 500 });
    }).toPass({ timeout: 10_000 });
  });
});

test.describe("when something else answers", () => {
  // Requests must reach page.route, not the service worker.
  test.use({ serviceWorkers: "block" });

  test.beforeEach(async ({ page }) => {
    await page.context().addCookies([{ name: sessionCookie, value: token, url: server.url }]);
    await lateFiles(page, async () => {
      await page.goto(server.url);
      await expect(link(page, "First plan")).toBeVisible();
    });
  });

  /** From now on the server's page is another build's, as after an upgrade. */
  const upgrade = (page: Page) =>
    page.route(`${server.url}/`, async (r) => {
      const res = await r.fetch().catch(() => null);
      if (!res) return r.abort();
      await r.fulfill({ response: res, body: (await res.text()).replace(/assets\/index-[^"]+\.js/, "assets/index-next.js") });
    });

  test("a screen whose old file is gone after a deploy reloads the page once and opens", { tag: "@onuse" }, async ({ page }) => {
    const loads = pageLoads(page);
    await page.route("**/assets/ArtifactPage*", (r) => (loads() ? r.continue() : r.fulfill({ status: 404 })));
    await upgrade(page);
    await link(page, "First plan").click();
    await expect(words(page, "First plan")).toBeVisible();
    expect(loads()).toBe(1);
  });

  test("an upgrade doesn't take words typed before the server went down", { tag: "@onuse" }, async ({ page }) => {
    const loads = pageLoads(page);
    await searchBox(page).fill("plan");
    await expect(link(page, "First plan")).toBeVisible();
    await server.outage(async () => {
      await openRow(page, "First plan");
      await expect(away(page)).toBeVisible();
      await upgrade(page);
    });
    await expect(byHand(page).getByRole("button", { name: "Reload" })).toBeVisible({ timeout: 20_000 });
    await expect(searchBox(page)).toHaveValue("plan");
    expect(loads()).toBe(0);
  });

  test("a proxy's maintenance page doesn't count as the server", { tag: "@onuse" }, async ({ page }) => {
    const loads = pageLoads(page);
    let asked = 0;
    await server.outage(async () => {
      await page.route(`${server.url}/`, (r) => {
        asked++;
        return r.fulfill({
          contentType: "text/html",
          body: '<title>Maintenance</title><div id="root"></div><script type="module" src="/assets/index-proxy.js"></script>',
        });
      });
      await openRow(page, "First plan");
      await expect.poll(() => asked).toBeGreaterThan(1);
      await expect(elsewhere(page)).toBeVisible();
      expect(loads()).toBe(0);
    });
    await page.unroute(`${server.url}/`);
    await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
    expect(loads()).toBe(0);
  });

  test("a proxy that wants a new sign-in isn't taken for a server that comes back by itself", { tag: "@onuse" }, async ({ page }) => {
    const loads = pageLoads(page);
    const { port } = new URL(server.url);
    await server.outage(async () => {
      // Another host for the browser, though this computer too: nothing listens there.
      const proxy = createServer((_, res) => res.writeHead(302, { location: "http://localhost:9/sign-in" }).end());
      await new Promise<void>((r) => proxy.listen(Number(port), "127.0.0.1", r));
      try {
        await openRow(page, "First plan");
        await expect(elsewhere(page).getByRole("button", { name: "Reload" })).toBeVisible();
        await expect(away(page)).toBeHidden();
      } finally {
        proxy.closeAllConnections();
        await new Promise((r) => proxy.close(r));
      }
    });
    await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
    expect(loads()).toBe(0);
  });

  test(
    "a proxy's page that the browser kept for a script isn't used in its place when the server is back",
    { tag: "@onuse" },
    async ({ page }) => {
      const loads = pageLoads(page);
      const { port } = new URL(server.url);
      await server.outage(async () => {
        const proxy = createServer((_, res) =>
          res.writeHead(200, { "content-type": "text/html; charset=utf-8" }).end("<title>Maintenance</title><h1>Back soon</h1>"),
        );
        await new Promise<void>((r) => proxy.listen(Number(port), "127.0.0.1", r));
        try {
          await openRow(page, "First plan");
          await expect(elsewhere(page)).toBeVisible();
        } finally {
          proxy.closeAllConnections();
          await new Promise((r) => proxy.close(r));
        }
      });
      await expect(words(page, "First plan")).toBeVisible({ timeout: 20_000 });
      await expect(elsewhere(page)).toBeHidden();
      expect(loads()).toBe(0);
    },
  );

  for (const [why, contentType, body] of [
    ["comes as a proxy's web page", "text/html", "<h1>Sign in</h1>"],
    ["fails with words nobody knows", "text/javascript", 'throw new Error("Engine 99 can\'t have this")'],
  ] as const) {
    test(`a dialog whose file ${why} doesn't empty the page`, async ({ page }) => {
      await page.route("**/assets/KeysHelp*", (r) => r.fulfill({ contentType, body }));
      await searchBox(page).fill("plan");
      await page.getByRole("button", { name: "More", exact: true }).first().click();
      await page.getByRole("menuitem", { name: /^Keys/ }).click();
      await expect(byHand(page).getByRole("button", { name: "Reload" })).toBeVisible();
      await expect(searchBox(page)).toHaveValue("plan");
      await expect(link(page, "First plan")).toBeVisible();
    });
  }

  test("an upgrade doesn't take a file picked while the server was down", async ({ page }) => {
    const loads = pageLoads(page);
    await page.getByRole("button", { name: "Add a note or files" }).click();
    const chooser = page.waitForEvent("filechooser");
    await page.getByRole("menuitem", { name: /Upload files/ }).click();
    await server.outage(async () => {
      await (await chooser).setFiles({ name: "photo.txt", mimeType: "text/plain", buffer: Buffer.from("a photo") });
      await expect(away(page)).toBeVisible();
      await upgrade(page);
    });
    await expect(byHand(page)).toBeVisible({ timeout: 20_000 });
    expect(loads()).toBe(0);
  });
});
