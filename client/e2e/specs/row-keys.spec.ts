// Native keyboard activation on the built library while a script or a search result is in flight.
import { join } from "node:path";
import { expect, test, type Page } from "@playwright/test";
import { repoRoot } from "../src/paths.ts";

test.use({ serviceWorkers: "block" });
const site = "https://library.test";
const rows = ["Plan red", "Plan blue"].map((title, i) => ({
  id: i ? "blue" : "red",
  title,
  status: "active",
  kind: "post",
  posts: 1,
  agent: "codex",
  machine: "demo",
  author: "agents",
  open_questions: 0,
  machine_id: "demo",
  session_id: "session",
  updated_at: Date.now() - 60000 - i,
  groups: { client: "m:demo", author: "agents" },
}));

test.beforeEach(async ({ page }) => {
  await page.route("**/*", async (route) => {
    const url = new URL(route.request().url());
    if (url.origin !== site) return route.abort();
    if (url.pathname === "/" || url.pathname.startsWith("/assets/") || url.pathname === "/config.js") {
      return route.fulfill({ path: join(repoRoot, "client/apps/web/dist", url.pathname === "/" ? "index.html" : url.pathname) });
    }
    const items = url.searchParams.get("q") === "plan blue" ? rows.slice(1) : rows;
    const replies: Record<string, unknown> = {
      version: { mode: "local", api: 1, features: [] },
      me: { owner_id: "o", role: "owner" },
      library: {
        items,
        counts: {
          total: 2,
          matching: items.length,
          needs_you: 0,
          starred: 0,
          clients: [{ key: "m:demo", name: "demo", total: 2, matching: items.length, needs_you: 0 }],
          agents: [],
          authors: [],
        },
        as_of: 1,
      },
      drafts: { drafts: [] },
      machines: { machines: [] },
      shared: { items: [] },
      "trusted-devices/requests": { requests: [] },
    };
    // Only navigation to the artifact matters here, not its contents.
    if (url.pathname.endsWith("/events/stream") || /^\/api\/v1\/(artifacts|threads)\//.test(url.pathname)) return;
    return route.fulfill({ json: replies[url.pathname.slice(8)] ?? {} });
  });
});

test.afterEach(async ({ page }) => {
  expect(await page.pageErrors()).toEqual([]);
});

async function hold(page: Page, match: RegExp | ((url: URL) => boolean)) {
  let release = () => {};
  let asked = false;
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route(match, async (route) => {
    asked = true;
    await held;
    await route.fallback();
  });
  return { release, asked: () => asked };
}

test("a draft does not open the previous artifact's menu", async ({ page }) => {
  await page.route("**/api/v1/drafts", (route) =>
    route.fulfill({ json: { drafts: [{ id: "d1", title: "Sketch", updated_at: Date.now() }] } }),
  );
  await page.goto(site);
  const draft = page.getByRole("link", { name: "Sketch, Only you" });
  await expect(draft).toBeVisible();
  await page.keyboard.press("j");
  const red = page.locator('a[data-row="red"]');
  await expect(red).toBeFocused();
  await page.keyboard.press("k");
  await expect(draft).toBeFocused();
  await page.keyboard.press(".");
  await expect(page.getByRole("menu")).toBeHidden();
  await page.keyboard.press("j");
  await expect(red).toBeFocused();
});

for (const size of [
  { width: 390, height: 844 },
  { width: 1280, height: 800 },
]) {
  test(`Sign in stays under a press as the preceding source finishes at ${size.width}`, async ({ page }) => {
    await page.setViewportSize(size);
    await page.addInitScript(() => {
      localStorage.setItem("cadenza.sources", JSON.stringify([{ id: "work.test", name: "Work", url: "https://work.test", addedAt: 1 }]));
    });
    await page.route("**/api/v1/version", (r) => r.fulfill({ json: { mode: "local", api: 1, features: [], web_sources: true } }));
    // The last ten land in a folded group. No new row should move the second band.
    const all = Array.from({ length: 60 }, (_, i) => ({
      ...rows[0],
      id: `item${i}`,
      updated_at: rows[0]!.updated_at - i,
      needs_you: i >= 5 && i < 11,
    }));
    await page.route(/\/api\/v1\/library\?/, (r) => {
      const last = new URL(r.request().url()).searchParams.has("cursor");
      return r.fulfill({
        json: {
          items: last ? all.slice(50) : all.slice(0, 50),
          next: last ? undefined : "last",
          as_of: 1,
          counts: { total: 60, matching: 60, needs_you: 6, starred: 0, clients: [], agents: [], authors: [] },
        },
      });
    });
    const answer = await hold(page, (url) => url.pathname.endsWith("/library") && url.searchParams.has("cursor"));
    try {
      await page.goto(site);
      const sign = page.getByRole("region", { name: "Work" }).getByRole("button", { name: "Sign in" });
      await expect(sign).toBeVisible();
      await expect(page.locator(".lib-more button")).toBeVisible();
      // The button is fully in sight, but not quite at the scroll limit.
      await sign.evaluate(async (el) => {
        await document.fonts.ready;
        el.addEventListener("click", (event) => {
          event.stopPropagation();
          el.setAttribute("data-clicked", "yes");
        });
        window.scrollTo(0, document.documentElement.scrollHeight - innerHeight - 48);
      });
      await expect.poll(answer.asked).toBe(true);
      await expect(sign).toBeInViewport({ ratio: 1 });
      const box = (await sign.boundingBox())!;
      await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
      await page.mouse.down();
      answer.release();
      await expect(page.locator(".lib-more.gone")).toHaveCSS("display", "none");
      await page.mouse.up();
      expect(await sign.getAttribute("data-clicked")).toBe("yes");
      expect(Math.abs((await sign.boundingBox())!.y - box.y)).toBeLessThan(1);
    } finally {
      answer.release();
    }
  });
}

for (const state of ["none", "pending", "cancelled", "expired", "cancelled and expired"]) {
  test(`Enter on a link while keys load: search shortcut ${state}`, async ({ page }) => {
    const keys = await hold(page, /\/assets\/lateKeys-[^/]+\.js$/);
    try {
      await page.goto(site);
      const link = page.locator('a[data-row="red"]');
      await expect(link).toBeVisible();
      await expect.poll(keys.asked).toBe(true);
      await link.focus();
      if (state !== "none") await page.keyboard.press("Control+k");
      if (state.includes("cancelled")) await page.keyboard.press("Escape");
      if (state.includes("expired")) {
        // Advance the age check without waiting or changing the browser's key event timestamps.
        await page.evaluate(() => {
          const now = performance.now.bind(performance);
          performance.now = () => now() + 3100;
        });
      }
      await expect(link).toBeFocused();
      await page.keyboard.press("Enter");
      if (state === "pending") {
        keys.release();
        await expect(page.getByRole("searchbox")).toBeFocused();
        await expect(page).toHaveURL(site + "/");
      } else await expect(page).toHaveURL(site + "/a/red");
    } finally {
      keys.release();
    }
  });
}

for (const query of ["pla", "plan blue"]) {
  test(`a focused result still opens when search changes from plan to ${query}`, async ({ page }) => {
    const answer = await hold(page, (url) => url.pathname.endsWith("/library") && url.searchParams.get("q") === query);
    try {
      await page.goto(site);
      const search = page.getByRole("searchbox", { name: "Find an artifact" });
      await search.fill("plan");
      await expect(page.getByRole("status").filter({ hasText: "match “plan”" })).toBeVisible();
      await search.fill(query);
      await expect.poll(answer.asked).toBe(true);
      await page.locator('a[data-row="red"]').focus();
      await page.keyboard.press("j");
      const blue = page.locator('a[data-row="blue"]');
      await expect(blue).toBeFocused();
      answer.release();
      await expect(page.locator(".lib-list")).toHaveAttribute("aria-busy", "false");
      await expect(page.locator("a[data-row]")).toHaveCount(query === "pla" ? 2 : 1);
      await expect(blue).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(page).toHaveURL(site + "/a/blue");
    } finally {
      answer.release();
    }
  });
}

test("a press across the move from groups to search opens the same row", async ({ page }) => {
  const answer = await hold(page, (url) => url.pathname.endsWith("/library") && url.searchParams.get("q") === "plan blue");
  try {
    await page.goto(site);
    const blue = page.locator('a[data-row="blue"]');
    await expect(blue).toBeVisible();
    await page.getByRole("searchbox", { name: "Find an artifact" }).fill("plan blue");
    await expect.poll(answer.asked).toBe(true);
    await blue.hover();
    await page.mouse.down();
    answer.release();
    await expect(page.getByRole("status").filter({ hasText: "match “plan blue”" })).toBeVisible();
    await expect(page.locator('a[data-row="red"]')).toBeAttached();
    await page.mouse.up();
    await expect(page).toHaveURL(site + "/a/blue");
  } finally {
    answer.release();
  }
});
