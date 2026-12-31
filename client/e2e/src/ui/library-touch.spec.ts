// The ⋯ button of a library row where nothing hovers: it shows on every row, takes a finger, and covers nothing.
import { fakeLibrary } from "@cadenza/app-state/test/library";
import { LIBRARY_ROWS, ROWS_NOW } from "@cadenza/app-state/test/libraryRows";
import type { DraftSummary, LibraryQuery } from "@cadenza/app-transport/api";
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test, type World } from "./world.ts";

const LONG = "What the checkout team decided about retries, refunds and late payments in the last quarter of the year";
const ROWS = [
  { ...LIBRARY_ROWS[17]!, starred: true },
  { ...LIBRARY_ROWS[2]!, id: "long", title: LONG, starred: true },
  { ...LIBRARY_ROWS[3]!, id: "archived", archived_by: { agent: "codex", at: ROWS_NOW - 3_600_000 } },
  ...LIBRARY_ROWS.slice(4, 16),
];
const DRAFT: DraftSummary = {
  id: "d1",
  title: LONG,
  first_line: "",
  client_name: "Chrome on Linux",
  updated_at: ROWS_NOW - 60_000,
} as DraftSummary;

/** The library as the full page, or in the sidebar beside an artifact. */
async function open(page: Page, world: World, where: "page" | "sidebar", textPx = 16) {
  const library = fakeLibrary([...ROWS]);
  await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  await page.clock.setFixedTime(ROWS_NOW);
  await page.route(/\/api\/v1\/library(\?|$)/, async (route) => {
    const asked = new URL(route.request().url()).searchParams;
    const query = { ...Object.fromEntries(asked), limit: Number(asked.get("limit") ?? 50), sessions: asked.has("sessions") };
    await route.fulfill({ json: await library.client.call("library", { query: query as LibraryQuery }) });
  });
  await page.route(/\/api\/v1\/drafts(\?|$)/, (route) => route.fulfill({ json: { drafts: [DRAFT] } }));
  await page.goto(where === "sidebar" ? `${world.url}/a/${Object.values(world.ids)[0]}` : world.url);
  await expect(rows(page).first()).toBeVisible();
  // The buttons come with a later file.
  await expect(rows(page).first().locator(".row-more")).toBeAttached();
  await page.evaluate((px) => document.documentElement.style.setProperty("font-size", `${px}px`, "important"), textPx);
  await page.evaluate(() => document.fonts.ready);
}

const rows = (page: Page) => page.locator(".lib-list .lrow");

/** Runs in the page: what is wrong with the ⋯ of each row. */
function faults() {
  const out: string[] = [];
  for (const row of document.querySelectorAll<HTMLElement>(".lib-list .lrow")) {
    const name = row.querySelector(".ttl")!.textContent;
    const more = row.querySelector<HTMLElement>(".row-more");
    if (!more) {
      out.push(`${name}: no button`);
      continue;
    }
    if (getComputedStyle(more).opacity !== "1") out.push(`${name}: the button can't be seen`);
    more.scrollIntoView({ block: "center" });
    const b = more.getBoundingClientRect();
    const hit = document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2);
    if (!hit || !more.contains(hit)) out.push(`${name}: a finger on the button meets something else`);
    if (b.width < 24 || b.height < 24) out.push(`${name}: the button is ${b.width} by ${b.height}`);
    for (const part of [".ttl", ".star-mark", ".top .when", ".from", ".type", ".see svg", ".wait", ".thumb", ".archby .linkbtn"]) {
      const el = row.querySelector<HTMLElement>(part);
      const box = el?.getBoundingClientRect();
      if (!el || !box?.width || !box.height) continue;
      const style = getComputedStyle(el);
      if (style.visibility === "hidden" || style.opacity === "0") out.push(`${name}: ${part} is hidden`);
      if (box.right > b.left + 0.5 && box.left < b.right - 0.5 && box.bottom > b.top + 0.5 && box.top < b.bottom - 0.5)
        out.push(`${name}: the button covers ${part}`);
    }
  }
  return out;
}

for (const width of [360, 390, 820]) {
  test.describe(`by touch, ${width} px`, () => {
    test.use({ viewport: { width, height: 800 }, hasTouch: true, isMobile: true, serviceWorkers: "block" });
    const places = width === 820 ? (["page", "sidebar"] as const) : (["page"] as const);
    for (const where of places) {
      for (const textPx of [16, 20, 24, 32])
        test(`every row of the ${where} shows its ⋯ and covers nothing with it, text of ${textPx} px`, async ({ page, world }) => {
          await open(page, world, where, textPx);
          expect(await page.evaluate(() => matchMedia("(hover: none)").matches)).toBe(true);
          expect(await rows(page).count()).toBeGreaterThan(5);
          expect(await page.evaluate(faults)).toEqual([]);
        });

      test(`a finger on the ⋯ of a row of the ${where} opens Star, Copy link and Archive`, async ({ page, world }) => {
        await open(page, world, where);
        const at = page.url();
        const more = rows(page).filter({ hasText: LIBRARY_ROWS[5]!.title }).first().locator(".row-more");
        await expect(more).toHaveCSS("opacity", "1");
        await more.tap();
        for (const name of ["Star", "Copy link", "Archive"])
          await expect(page.getByRole("menuitem", { name: new RegExp(`^${name}`) }).first()).toBeVisible();
        expect(page.url()).toBe(at);
      });
    }
  });
}

test.describe("with a mouse", () => {
  test.use({ viewport: { width: 820, height: 800 }, serviceWorkers: "block" });
  test("the ⋯ still comes with the pointer, in the thumbnail's place", async ({ page, world }) => {
    await open(page, world, "page");
    const row = rows(page).filter({ hasText: LIBRARY_ROWS[5]!.title }).first();
    const more = row.locator(".row-more");
    const thumb = row.locator(".thumb");
    await expect(more).toHaveCSS("opacity", "0");
    await expect(thumb).toHaveCSS("opacity", "1");
    await row.hover();
    await expect(more).toHaveCSS("opacity", "1");
    await expect(thumb).toHaveCSS("opacity", "0");
    const [b, t] = [(await more.boundingBox())!, (await thumb.boundingBox())!];
    expect(b.x + b.width / 2).toBeCloseTo(t.x + t.width / 2, 0);
    await expect(row.locator(".row")).toHaveCSS("padding-right", "14px");
  });
});
