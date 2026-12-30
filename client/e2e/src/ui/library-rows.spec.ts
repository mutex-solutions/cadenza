// The rows of the library at the widths they are read at: from whom, what it is, who can see it, what waits and when stand
// at the same places on every row, and nothing moves under the pointer.
import { fakeLibrary } from "@cadenza/app-state/test/library";
import { LIBRARY_ROWS, ROWS_NOW } from "@cadenza/app-state/test/libraryRows";
import type { LibraryItem, LibraryQuery } from "@cadenza/app-transport/api";
import { createClient } from "@cadenza/app-transport";
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test, type World } from "./world.ts";

test.use({ serviceWorkers: "block" });

const VIEWS = { sidebar: 1280, wide: 1280, narrow: 390 } as const;
type View = keyof typeof VIEWS;

/** The library with the rows of the fixture, in the sidebar beside an artifact or as the full page. */
async function open(page: Page, world: World, view: View, by: string, rows: readonly LibraryItem[] = LIBRARY_ROWS) {
  const library = fakeLibrary([...rows]);
  await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  await page.clock.setFixedTime(ROWS_NOW);
  await page.addInitScript((group) => group && localStorage.setItem("cadenza.groupBy", group), by);
  await page.route(/\/api\/v1\/library(\?|$)/, async (route) => {
    const asked = new URL(route.request().url()).searchParams;
    const query = { ...Object.fromEntries(asked), limit: Number(asked.get("limit") ?? 50), sessions: asked.has("sessions") };
    await route.fulfill({ json: await library.client.call("library", { query: query as LibraryQuery }) });
  });
  await page.route(/\/api\/v1\/drafts(\?|$)/, (route) => route.fulfill({ json: { drafts: [] } }));
  await page.setViewportSize({ width: VIEWS[view], height: 900 });
  await page.goto(view === "sidebar" ? `${world.url}/a/${Object.values(world.ids)[0]}` : world.url);
  await expect(list(page).locator(".lrow").first()).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  return library;
}

const list = (page: Page) => page.locator(".lib-list");
const part = (page: Page, name: string) => list(page).getByRole("region", { name, exact: true });

/** Opens every heading, line and box, so that every row is there. */
async function openAll(page: Page) {
  const shut = list(page)
    .locator('.older-h[aria-expanded="false"], .sess-fold[aria-expanded="false"]')
    .or(list(page).getByRole("button", { name: /^Show \d+ more/ }));
  while (await shut.count()) await shut.first().click();
}

/** Runs in the page: where the parts of each row stand. */
function measure() {
  const px = (n: number) => {
    const rounded = Math.round(n * 2) / 2;
    return rounded === 0 ? 0 : rounded;
  };
  const box = (e: Element) => e.getBoundingClientRect();
  return [...document.querySelectorAll(".lib-list .lrow")].map((row) => {
    const one = (s: string) => row.querySelector<HTMLElement>(s);
    const [text, title, from, type, see, when, wait] = [".rtx", ".ttl", ".from", ".type", ".see", ".top .when", ".wait"].map(one);
    const left = (e: Element) => px(box(e).left - box(row).left);
    const whole = (e: HTMLElement) => e.scrollWidth <= e.clientWidth + 1;
    const facts = box(one(".facts")!);
    const words = [...row.querySelectorAll(".det, .ws > span")].map(box).filter((b) => b.top < facts.bottom - 2);
    const gone = [...row.querySelectorAll(".ws > span")].some((w) => box(w).top >= facts.bottom - 2);
    return {
      title: title!.textContent,
      starts: { title: left(title!), from: left(one(".mark")!) },
      type: left(type!),
      // Room the line has left over: only a full one, which may have lost words too, lets the type start earlier.
      room: gone ? 0 : Math.max(box(one(".fl")!).width, box(see!).left - box(one(".fl")!).right - 6),
      ends: { sign: px(box(one(".see svg")!).right - box(text!).right), when: px(box(when!).right - box(text!).right) },
      // It grows with the text and is never under 16 px, also where a desktop's text is smaller.
      sign: box(one(".see svg")!).width / Math.max(16, parseFloat(getComputedStyle(document.documentElement).fontSize)),
      lines: Math.round(box(title!).height / parseFloat(getComputedStyle(title!).lineHeight)),
      height: box(row).height,
      whole: whole(from!) && box(from!).right <= box(type!).left,
      typeWhole: whole(type!),
      // What waits is whole, and ends before the sign or in a line of its own.
      waits: !wait || (box(wait).right <= box(text!).right + 1 && (box(wait).top >= facts.bottom - 1 || box(wait).right <= box(see!).left)),
      // A word that shows is not under the next one.
      cut:
        words.some((b) => b.right > box(text!).right + 1) ||
        [...row.querySelectorAll(".det")].some((d) => box(d).top < facts.bottom - 2 && box(d).right > box(see!).left + 1),
      said: /, from .+/.test(row.querySelector(".row")!.getAttribute("aria-label")!) && !!from!.title && !!see!.title,
    };
  });
}

test("row measurements keep a half-pixel offset but give rounded zero no sign", async ({ page, world }) => {
  await open(page, world, "wide", "date");
  await page.addStyleTag({ content: ".lrow .see svg { translate: -0.5px; } .lrow .top .when { translate: -0.125px; }" });
  const rows = await page.evaluate(measure);
  expect(rows[0]!.ends).toEqual({ sign: -0.5, when: 0 });
});

for (const view of Object.keys(VIEWS) as View[])
  for (const by of ["date", "client", "author"])
    test(`every row has its parts at the same places: ${view}, by ${by}`, async ({ page, world }) => {
      await open(page, world, view, by);
      await openAll(page);
      const rows = await page.evaluate(measure);
      expect(rows).toHaveLength(LIBRARY_ROWS.length);
      const { starts, ends } = rows[0]!;
      expect(ends).toEqual({ sign: 0, when: 0 });
      for (const row of rows) {
        expect.soft(row, row.title!).toMatchObject({ starts, ends, sign: 1, whole: true, waits: true, cut: false, said: true });
        expect.soft(row.lines, row.title!).toBeLessThanOrEqual(2);
      }
      const column = Math.max(...rows.filter((r) => r.room > 1).map((r) => r.type));
      expect(rows.filter((r) => r.type !== column && r.room > 1).map((r) => r.title)).toEqual([]);
      // Only beside a state in the sidebar is a type ever shortened.
      expect(rows.filter((r) => !r.typeWhole).map((r) => r.title)).toEqual(view === "sidebar" ? expect.any(Array) : []);
    });

test("by date is how a library shows that nobody has chosen for: headings, five rows, five more", async ({ page, world }) => {
  await open(page, world, "wide", "");
  await expect(list(page).getByRole("heading")).toHaveText([
    "Needs you",
    "Starred",
    "Today",
    "Yesterday",
    "Last 7 days",
    "December 2026",
    "November 2026",
  ]);
  const needs = part(page, "Needs you").locator(".lrow");
  await expect(needs).toHaveCount(5);
  await part(page, "Needs you")
    .getByRole("button", { name: /^Show 1 more/ })
    .click();
  await expect(needs).toHaveCount(6);
  await part(page, "Needs you")
    .getByRole("button", { name: /^Show fewer/ })
    .click();
  await expect(needs).toHaveCount(5);
  // One list for a filter: what it finds stands together.
  await page.getByRole("button", { name: /^Needs you/ }).click();
  await expect(list(page).locator(".lrow")).toHaveCount(6);
  await expect(list(page).getByRole("heading")).toHaveCount(0);
});

test("a None that was chosen before is Date now", async ({ page, world }) => {
  await open(page, world, "wide", "none");
  await expect(list(page).getByRole("heading", { name: "Yesterday" })).toBeVisible();
  await page.getByRole("button", { name: "Group by: Date" }).click();
  await expect(page.getByRole("menuitemradio")).toHaveText([/^✓?Date/, /^Client/, /^Author/]);
});

test("nothing moves under the pointer: the menu's button takes the time's place", async ({ page, world }) => {
  await open(page, world, "sidebar", "date");
  const row = part(page, "Today").locator(".lrow").nth(1);
  const places = () =>
    row.evaluate((el) =>
      [".ttl", ".mark", ".type", ".see", ".facts"].map((s) => JSON.stringify(el.querySelector(s)!.getBoundingClientRect())),
    );
  await row.scrollIntoViewIfNeeded();
  const before = await places();
  await row.hover();
  await expect(row.locator(".row-more")).toHaveCSS("opacity", "1");
  await expect(row.locator(".top .when")).toHaveCSS("visibility", "hidden");
  expect(await places()).toEqual(before);
});

test("a changed row keeps its place and says so, until Show", async ({ page, world }) => {
  const changed = LIBRARY_ROWS.find((r) => r.title.includes("PostgreSQL 17"))!;
  const library = await open(page, world, "wide", "date");
  await part(page, "Last 7 days")
    .getByRole("button", { name: /^Show \d+ more/ })
    .click();
  await expect(part(page, "Last 7 days").getByText(changed.title)).toBeVisible();
  library.put(changed.id, { updated_at: ROWS_NOW - 120_000, posts: 5, status: "active", unread: true });
  // The server tells the page of a change, and the page asks for the list.
  const client = createClient({ baseUrl: world.url, token: () => world.token });
  const params = { id: Object.values(world.ids)[0]! };
  await client.call("star", { params });
  await client.call("unstar", { params });
  const pill = page.getByRole("button", { name: "1 update. Show it." });
  await expect(pill).toHaveText("1 update · Show");
  const row = part(page, "Last 7 days").locator(".lrow", { hasText: changed.title });
  await expect(row.locator(".wait")).toHaveText("Updated");
  await pill.click();
  await expect(part(page, "Today").locator(".ttl").first()).toHaveText(changed.title);
  await expect(pill).toHaveCount(0);
});

/** The words beside a row's sign that show, whole. */
const wordsOf = (page: Page, title: string) =>
  list(page)
    .locator(".lrow", { hasText: title })
    .first()
    .evaluate((row) => {
      const line = row.querySelector(".facts")!.getBoundingClientRect();
      return [...row.querySelectorAll(".see span:not(.ws)")]
        .filter((w) => w.getBoundingClientRect().top < line.bottom - 2)
        .map((w) => w.textContent);
    });

test("a full line keeps its special words and lets empty room go, and Public stays when who published it leaves", async ({
  page,
  world,
}) => {
  const [photos, cart] = ["Brand photos", "the cart page"].map((t) => LIBRARY_ROWS.find((r) => r.title.includes(t))!);
  const rows = [photos!, { ...cart!, template: "plan" }, { ...cart!, id: "own", title: "Mine", agent: "codex", shared_with: 2 }];
  await open(page, world, "narrow", "date", rows);
  expect(await wordsOf(page, "Brand photos")).toEqual(["Agents on vm0"]);
  expect(await wordsOf(page, "the cart page")).toEqual(["Public"]);
  expect(await wordsOf(page, "Mine")).toContain("Public");
});

test("a long title of a template is shortened, not what is special about the row", async ({ page, world }) => {
  const cart = LIBRARY_ROWS.find((r) => r.title.includes("the cart page"))!;
  const row = {
    ...cart,
    id: "report",
    title: "Mine",
    template: "report",
    template_title: "Báo cáo tuần của nhóm bán hàng miền Bắc và miền Trung ".repeat(2).slice(0, 80),
  };
  await open(page, world, "wide", "date", [row]);
  expect(await wordsOf(page, "Mine")).toContain("Public");
});

test("the name and the type don't read as one phrase", async ({ page, world }) => {
  await open(page, world, "wide", "date");
  const row = list(page).locator(".lrow", { hasText: "Checkout: approve the mobile layout" });
  const { gap, same } = await row.evaluate((el) => {
    const [name, type] = [el.querySelector(".from > span")!, el.querySelector(".type")!];
    const gap = type.getBoundingClientRect().left - name.getBoundingClientRect().right;
    return { gap, same: getComputedStyle(name).color === getComputedStyle(type).color };
  });
  expect(gap).toBeGreaterThan(12);
  expect(same).toBe(false);
});

test("in large text two titles never read the same", async ({ page, world }) => {
  const one = LIBRARY_ROWS[2]!;
  const rows = [1, 2, 3, 4].map((n) => ({ ...one, id: `q${n}`, title: `Quarterly data dictionary #${n}` }));
  for (const view of ["narrow", "sidebar"] as const) {
    await open(page, world, view, "date", rows);
    await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
    const hidden = await list(page)
      .locator(".ttl")
      .evaluateAll((all) => all.filter((t) => t.scrollHeight > t.clientHeight + 1).map((t) => t.textContent));
    expect(hidden, view).toEqual([]);
    // The sign stands at the end of the name's line, the type under the name.
    const places = await list(page)
      .locator(".lrow")
      .evaluateAll((all) =>
        all.map((row) => {
          const [mark, name, sign, type] = [".mark", ".from > span", ".see svg", ".type"].map((s) =>
            row.querySelector(s)!.getBoundingClientRect(),
          );
          return {
            beside: name!.left - mark!.right < 12,
            sameLine: Math.abs(mark!.top + mark!.height / 2 - sign!.top - sign!.height / 2) < 4,
            under: type!.left - mark!.left,
          };
        }),
      );
    expect(places, view).toEqual(rows.map(() => ({ beside: true, sameLine: true, under: 0 })));
  }
});

test("a starred row shows its star and says it, except under Starred", async ({ page, world }) => {
  await open(page, world, "wide", "date", [{ ...LIBRARY_ROWS[17]!, starred: true }, LIBRARY_ROWS[23]!]);
  await expect(part(page, "Needs you").locator(".star-mark")).toBeVisible();
  await expect(part(page, "Needs you").getByRole("link", { name: /^Pick a job queue for the email sender, starred, / })).toBeVisible();
  await expect(part(page, "Needs you").locator(".wait")).toHaveText("Asks a question");
  await expect(part(page, "Starred").locator(".lrow")).toHaveCount(1);
  await expect(part(page, "Starred").locator(".star-mark")).toHaveCount(0);
  await expect(part(page, "Starred").getByRole("link", { name: /, starred,/ })).toHaveCount(0);
});

test("by client a row doesn't repeat the headings above it", async ({ page, world }) => {
  await open(page, world, "wide", "client");
  await openAll(page);
  const rows = list(page).getByRole("region", { name: "macbook" }).locator(".sess", { hasText: "shop-api" }).locator(".row");
  expect(await rows.count()).toBeGreaterThan(3);
  for (const row of await rows.all()) {
    expect((await row.locator(".det").allTextContents()).join()).not.toMatch(/macbook|shop-api/);
    expect(await row.getAttribute("aria-label")).not.toMatch(/shop-api|session [0-9a-z]{4}\b/);
  }
  await expect(list(page).locator(".sess-h .mark").first()).toBeVisible();
});

test("on a phone's width what you tap is 44 px high", async ({ page, world }) => {
  await open(page, world, "narrow", "date");
  for (const what of [".lrow > .row", ".box-more .linkbtn", ".search-in"]) {
    const heights = await page.locator(what).evaluateAll((all) => all.map((e) => e.getBoundingClientRect().height));
    expect(Math.min(...heights), what).toBeGreaterThanOrEqual(44);
  }
});
