// Exercise a built app with deterministic catalog and artifact responses, without a server.
import { expect, test, type Page } from "@playwright/test";
import { join } from "node:path";
import { repoRoot } from "../src/paths.ts";
// The site exists only in the routes below, which a service worker would go around.
test.use({ serviceWorkers: "block" });
const site = "https://app.test";
const block = { name: "week-card", kind: "block", source: "agent", version: 1, group: "yours", use_for: "Weekly reports" };
const definition = { fields: [{ name: "title", type: "text", required: true }] };
async function open(page: Page, path: string, extra: Record<string, unknown>) {
  const outside: string[] = [];
  const replies: Record<string, unknown> = {
    version: { features: ["templates"], mode: "local", api: 1, server: "1.0.0" },
    me: { owner_id: "o" },
    threads: { threads: [] },
    library: { items: [], counts: {}, as_of: 1 },
    events: { events: [], last: 1 },
    drafts: { drafts: [] },
    machines: { machines: [] },
    "trusted-devices/requests": { requests: [] },
    catalog: { recent: [block], items: [block] },
    "catalog/block/week-card": { entry: block, definition },
    ...extra,
  };
  // Only the network: WebKit also asks the routes for the blobs a frame has already.
  const network = (u: URL) => /^https?:$/.test(u.protocol);
  await page.route(network, async (route) => {
    const u = new URL(route.request().url());
    if (u.origin !== site) {
      outside.push(u.origin);
      return route.abort();
    }
    if (u.pathname.startsWith("/api/v1/")) return route.fulfill({ json: replies[u.pathname.slice(8)] ?? {} });
    const file =
      u.pathname === "/page-frame.html" || u.pathname.startsWith("/assets/") || u.pathname.endsWith(".js") ? u.pathname : "/index.html";
    return route.fulfill({ path: join(repoRoot, "client/apps/web/dist", file) });
  });
  await page.goto(site + path);
  return outside;
}

test("twenty closed blocks load before printing and keep their pictures", async ({ page, browserName }) => {
  const html: Record<string, string> = {};
  const slots = Array.from({ length: 20 }, (_, i) => {
    const sha256 = String(i).padStart(64, "0");
    html[sha256] =
      `<div style="height:180px">Marker-${i}-end<img data-cz-file="picture"><img src="https://outside.test/sample"></div><script>document.body.dataset.ready="yes"</script>`;
    const pictures = [{ name: "dot.png", type: "image/png", sha256: "picture", size: 68 }];
    const file = {
      sha256,
      name: `block-${i}.html`,
      type: "text/html",
      size: 300,
      block: { name: block.name, version: 1, data: {}, pictures },
    };
    return { name: `week_${i}`, label: `Week ${i}`, block: "webpage", value: { file } };
  });
  const outside = await open(page, "/templates/new/block/week-card", {
    "pages/preview": { view: { slots }, html },
    "files/picture": {
      url: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGNoAAAAggCBd81ytgAAAABJRU5ErkJggg==",
    },
  });
  await page.getByRole("textbox", { name: "Title" }).fill("Twenty weeks");
  await expect(page.locator(".cz-page:not(.cz-measuring) iframe")).toHaveCount(20);
  await expect(page.locator(".cz-page-line")).toHaveCount(0);
  const last = page.frameLocator(".cz-page iframe").last();
  await expect(last.locator("body")).toHaveAttribute("data-ready", "yes");
  await expect(last.locator("[data-cz-file]")).toHaveJSProperty("naturalWidth", 1);
  if (browserName === "chromium") {
    const pdf = await page.pdf({
      format: "A4",
      ...(process.env.CADENZA_SHOTS ? { path: join(process.env.CADENZA_SHOTS, "twenty.pdf") } : {}),
    });
    expect(pdf.byteLength).toBeGreaterThan(1000);
  }
  expect(outside).toEqual([]);
});

test("a stale addition stays in the form for the reader", async ({ page }) => {
  const thread = { id: "t1", title: "Agent report", kind: "post", agent: "agent", status: "active", posts: 1, updated_at: 1 };
  const post = {
    id: "p_1",
    seq: 1,
    title: thread.title,
    created_at: 1,
    attachments: [{ index: 0, template: "plan", data: { slots: [{ name: "summary", label: "Summary", block: "text", value: "Hello" }] } }],
  };
  await open(page, "/a/t1", {
    "threads/t1": { thread, posts: [post], questions: [], replies: [] },
    "artifacts/t1/access": { rule: "follow", grants: [] },
    access: { level: 2 },
    "access-requests": { requests: [] },
    machines: { machines: [] },
    sessions: { sessions: [] },
  });
  await page.route("**/artifacts/t1/page", (route) =>
    route.fulfill({ status: 409, json: { error: { kind: "conflict", message: "a newer version is ready" } } }),
  );
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await page.getByRole("button", { name: "Add a block here" }).last().click();
  await page.getByText("Week card", { exact: true }).click();
  const title = page.getByRole("textbox", { name: "Title" });
  await title.fill("Still here");
  await page.getByText("Save version").click();
  await expect(page.getByRole("alert")).toHaveText("A newer version is ready.");
  await expect(title).toHaveValue("Still here");
});

test("catalog previews fill the card and filters stay on one row", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page, "/templates/browse", {});
  const card = page.locator(".tpl .card").first();
  await expect(card).toBeVisible();
  expect(await card.evaluate((el) => el.firstElementChild?.clientWidth)).toBe(await card.evaluate((el) => el.clientWidth));
  const filters = page.getByRole("group", { name: "Show" });
  expect(await filters.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  expect(await filters.evaluate((el) => new Set([...el.children].map((c) => c.getBoundingClientRect().top)).size)).toBe(1);
});

test("a built-in sample follows the dark catalog", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await open(page, "/templates", { catalog: { items: [], recent: [{ ...block, source: "builtin", html: "<b>Example</b>" }] } });
  const sample = page.frameLocator(".tpl iframe").locator("b");
  await expect(sample).toHaveCSS("color", "rgb(233, 233, 238)");
});

test("a filled note block is a live, closed frame rather than an image", async ({ page }) => {
  const file = {
    name: "week-card-1.block.html",
    type: "text/html",
    size: 31,
    sha256: "week",
    block: { name: block.name, version: 1, data: { title: "In a note" } },
  };
  await open(page, "/new", {
    version: { features: ["notes", "templates"], api: 1, server: "1.0.0" },
    "blocks/week-card/fill": file,
    "files/week": { url: site + "/api/v1/inline" },
  });
  await page.route("**/api/v1/inline", (r) => r.fulfill({ contentType: "text/html", body: "<b>In a note</b>" }));
  await page.getByRole("button", { name: "Add a block" }).click();
  await page.getByText("Week card", { exact: true }).click();
  await page.getByRole("textbox", { name: "Title" }).fill("In a note");
  await page.getByText("Insert block").click();
  const words = page.frameLocator(".cm-content iframe").locator("b");
  await expect(words).toHaveText("In a note");
  // It starts where the note's own text does.
  expect(await words.evaluate((el) => el.getBoundingClientRect().left)).toBe(0);
});

const sheet = (n: number) => `<div style="height:${n}px">tall</div>`;

test("the screens of templates take the theme's font", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("cadenza.look", JSON.stringify({ style: "soft" })));
  await open(page, "/templates/browse", {});
  const font = (selector: string) =>
    page
      .locator(selector)
      .first()
      .evaluate((el) => getComputedStyle(el).fontFamily);
  await expect(page.locator(".tpl .card")).toBeVisible();
  for (const part of [".tpl", ".tpl h1", ".tpl h2", ".tpl .btn"]) expect(await font(part)).toBe(await font("body"));
});

test("a sample is as high as what it shows, one under the other beside the sidebar", async ({ page }) => {
  await page.setViewportSize({ width: 768, height: 900 });
  await open(page, "/templates/item/block/week-card", {
    "catalog/block/week-card": {
      entry: { ...block, waiting_version: 2, html: sheet(300) },
      definition,
      versions: [{ version: 2, definition }],
      used_in: [],
    },
    "catalog/check": { entry: { ...block, html: sheet(900) } },
  });
  const frames = page.locator(".tpl iframe");
  await expect(frames).toHaveCount(2);
  await expect.poll(async () => (await frames.first().boundingBox())?.height).toBe(300);
  await expect.poll(async () => (await frames.last().boundingBox())?.height).toBe(448);
  const [first, last] = [await frames.first().boundingBox(), await frames.last().boundingBox()];
  expect(last?.x).toBe(first?.x);
  expect(await frames.first().getAttribute("sandbox")).not.toContain("allow-same-origin");
});

test("what opens on a template's page has the app's chevron, not the browser's triangle", async ({ page }) => {
  await open(page, "/templates/item/block/week-card", {});
  const parts = page.locator(".tpl summary");
  await expect(parts).toHaveText(["For agents", "Ask an agent to change it"]);
  for (const part of await parts.all()) {
    // Only a list item has the browser's marker.
    await expect(part).toHaveCSS("display", "flex");
    const chevron = part.locator("svg");
    await expect(chevron).toHaveCSS("transform", "none");
    await part.click();
    await expect(chevron).toHaveCSS("transform", "matrix(0, 1, -1, 0, 0, 0)");
  }
});

test("a small sample keeps clear of the card's edges", async ({ page }) => {
  await open(page, "/templates/browse", { catalog: { recent: [], items: [{ ...block, html: "<b>Budget</b>" }] } });
  const card = (await page.locator(".tpl .sample-card").boundingBox())!;
  const frame = (await page.locator(".tpl .sample-card iframe").boundingBox())!;
  expect(frame.x - card.x).toBeGreaterThanOrEqual(8);
  expect(card.x + card.width - frame.x - frame.width).toBeGreaterThanOrEqual(8);
});

test("with very large text the cards go one under the other and no filter is cut off", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page, "/templates/browse", { catalog: { recent: [], items: [block, { ...block, name: "weekly-numbers" }] } });
  await page.addStyleTag({ content: "html{font-size:200% !important}" });
  const cards = page.locator(".tpl .card");
  await expect(cards).toHaveCount(2);
  await expect.poll(async () => (await cards.last().boundingBox())?.x).toBe((await cards.first().boundingBox())?.x);
  const filters = page.getByRole("group", { name: "Show" });
  expect(await filters.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
});

test("the sidebar's menu opens over the cards", async ({ page }) => {
  await page.setViewportSize({ width: 768, height: 900 });
  await open(page, "/templates/browse", {
    catalog: { recent: [], items: Array.from({ length: 6 }, (_, i) => ({ ...block, name: `card-${i}`, html: sheet(90) })) },
  });
  await expect(page.locator(".tpl .card")).toHaveCount(6);
  await page.locator(".side-h .ibtn").last().click();
  const menu = page.getByRole("menu").first();
  const box = (await menu.boundingBox())!;
  const covered = await page.evaluate(
    ([x, top, bottom]) => {
      // Pictures take no presses; without this they would not count as being on top.
      for (const el of document.querySelectorAll<HTMLElement>(".sample-card")) el.inert = false;
      const points = Array.from({ length: 20 }, (_, i) => document.elementFromPoint(x!, top! + ((bottom! - top!) * (i + 0.5)) / 20));
      return points.filter((el) => !el?.closest("[role=menu]")).length;
    },
    [box.x + box.width - 12, box.y, box.y + box.height],
  );
  expect(covered).toBe(0);
  const templates = menu.getByRole("menuitem", { name: "Templates" });
  await expect(templates.locator("svg")).toHaveCount(1);
  await expect(page.locator(".side-tools").getByRole("link", { name: "Templates" })).toHaveAttribute("aria-current", "page");
});
