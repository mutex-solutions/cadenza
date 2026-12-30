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
