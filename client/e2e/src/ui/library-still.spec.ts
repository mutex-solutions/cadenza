// The library's rows stay where they first showed when the share requests above them are answered late.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test, type World } from "./world.ts";

// Requests are held back here, not in the service worker.
test.use({ serviceWorkers: "block" });

declare global {
  interface Window {
    /** Where what is watched, by default the first row, was when it could first be seen. */
    firstTop?: number;
  }
}

const top = (page: Page) =>
  page
    .locator(".lib-main .lrow")
    .first()
    .evaluate((el) => el.getBoundingClientRect().top);
const request = (page: Page) => page.getByText(/Alex Le wants/).first();

/** Runs in the page: looks at every frame until a row, or what else is asked for, can be seen. */
function watchFirstRow(what: string | undefined) {
  window.firstTop = undefined;
  const look = () => {
    const row = document.querySelector(what ?? ".lib-main .lrow");
    if (row?.checkVisibility({ visibilityProperty: true })) window.firstTop = row.getBoundingClientRect().top;
    else requestAnimationFrame(look);
  };
  look();
}

/** The answer about share requests, whatever the app asks for with it. */
const SHARED = "**/api/v1/shared*";

/** What a test holds back, and whether the page asked for it: a test that held nothing proves nothing. */
const held = new Map<string | RegExp, boolean>();
test.beforeEach(() => held.clear());
test.afterEach(({}, info) => {
  if (info.status !== "passed") return;
  expect([...held].filter(([, asked]) => !asked).map(([what]) => String(what))).toEqual([]);
});

/** Holds back an answer, by default the one about share requests, until the returned function is called. */
async function hold(page: Page, what: string | RegExp = SHARED) {
  let open = () => {};
  const gate = new Promise<void>((done) => (open = done));
  held.set(what, false);
  await page.route(what, async (route) => {
    held.set(what, true);
    await gate;
    await route.continue();
  });
  return open;
}

const signIn = (page: Page, world: World) => page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);

const frames = (page: Page) =>
  page.evaluate(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));

for (const width of [412, 1280]) {
  test.describe(`${width} px`, () => {
    test.use({ viewport: { width, height: 915 } });
    test("the rows don't move when share requests come late on a first load", async ({ page, world }) => {
      await signIn(page, world);
      await page.addInitScript(watchFirstRow, undefined);
      const answer = await hold(page);
      await page.goto(world.url);
      await page.locator(".lib-main .lrow").first().waitFor({ state: "attached" });
      await frames(page);
      answer();
      await request(page).waitFor();
      await frames(page);
      expect(await page.evaluate(() => window.firstTop)).toBeCloseTo(await top(page), 0);
    });

    test("the rows don't move when you come back to the library", async ({ page, world }) => {
      await signIn(page, world);
      await page.goto(world.url);
      await request(page).waitFor();
      await page.locator(".lrow > a").first().click(); // the first row, so that nothing scrolls
      await page.waitForURL(/\/a\//);
      await expect(request(page)).toHaveCount(0);
      const answer = await hold(page);
      await page.evaluate(watchFirstRow, undefined);
      await page.goBack();
      await page.waitForFunction(() => window.firstTop !== undefined);
      await frames(page);
      answer();
      await request(page).waitFor();
      await frames(page);
      expect(await page.evaluate(() => window.firstTop)).toBeCloseTo(await top(page), 0);
    });
  });
}

test("Loading… doesn't move when share requests come before the rows", async ({ page, world }) => {
  await page.setViewportSize({ width: 412, height: 915 });
  await signIn(page, world);
  const [requests, rows] = [await hold(page), await hold(page, "**/api/v1/library?*")];
  await page.goto(world.url);
  // The app says it too as it starts, and the hidden list below the one that shows.
  const loading = page.locator(".lib-main").getByText("Loading…", { exact: true }).filter({ visible: true });
  await loading.waitFor();
  const before = await loading.evaluate((el) => el.getBoundingClientRect().top);
  requests();
  await request(page).waitFor({ state: "attached" });
  await frames(page);
  expect(await loading.evaluate((el) => el.getBoundingClientRect().top)).toBe(before);
  rows();
  await expect(request(page)).toBeVisible();
});

test("Loading… stays until the rows show, and the first row gets the focus of g l then", async ({ page, world }) => {
  await signIn(page, world);
  await page.goto(`${world.url}/a/${world.ids.a1}`);
  await page.locator("#main h1").first().waitFor();
  await hold(page);
  await page.keyboard.press("g");
  await page.keyboard.press("l");
  const row = page.locator(".lib-main .lib-list [data-row][tabindex='0']").first();
  await row.waitFor({ state: "attached" });
  await expect(page.locator(".lib-main").getByText("Loading…", { exact: true })).toBeVisible();
  await expect(row).toBeVisible({ timeout: 10_000 });
  await expect(page.locator(".lib-main").getByText("Loading…", { exact: true })).toHaveCount(0);
  await expect(row).toBeFocused();
});

test("the rows wait for share requests only once, not again after a search", async ({ page, world }) => {
  await signIn(page, world);
  await hold(page);
  await page.goto(world.url);
  const row = page.locator(".lib-main .lrow").first();
  await expect(row).toBeVisible({ timeout: 10_000 });
  const search = page.locator(".lib-main input[type=search]");
  await search.fill("no such artifact");
  await expect(page.locator(".lib-empty")).toBeVisible();
  await search.fill("");
  await row.waitFor({ state: "attached" });
  await expect(row).toBeVisible({ timeout: 1_500 });
});

test("the rows don't move when you come back in a narrower window", async ({ page, world }) => {
  await page.setViewportSize({ width: 1280, height: 915 });
  await signIn(page, world);
  await page.goto(world.url);
  await request(page).waitFor();
  await page.locator(".lrow > a").first().click();
  await page.waitForURL(/\/a\//);
  await expect(request(page)).toHaveCount(0);
  await page.setViewportSize({ width: 412, height: 915 });
  const answer = await hold(page);
  await page.evaluate(watchFirstRow, undefined);
  await page.goBack();
  await page.waitForFunction(() => window.firstTop !== undefined);
  await Promise.all([page.waitForResponse(SHARED), answer()]);
  await frames(page);
  expect(await page.evaluate(() => window.firstTop)).toBeCloseTo(await top(page), 0);
});

test("the rows of a big library don't move when starred ones from further down come late", async ({ page, dense }) => {
  await page.setViewportSize({ width: 412, height: 915 });
  await signIn(page, dense);
  const group = ".lib-main .lsec:nth-of-type(2)"; // the one under Starred
  await page.addInitScript(watchFirstRow, group);
  const lower = /\/api\/v1\/library\?.*(star|need)=/;
  const answer = await hold(page, lower);
  await Promise.all([page.waitForRequest(lower), page.waitForResponse(SHARED), page.goto(dense.url)]);
  await frames(page);
  await Promise.all([page.waitForResponse(/\/api\/v1\/library\?.*star=/), answer()]);
  await page.waitForFunction(() => window.firstTop !== undefined);
  await frames(page);
  expect(await page.evaluate(() => window.firstTop)).toBeCloseTo(
    await page.locator(group).evaluate((el) => el.getBoundingClientRect().top),
    0,
  );
});

test("+ and ⋯ look the same before their menus have loaded, and a press then opens the menu", async ({ page, world }) => {
  await signIn(page, world);
  // Their code, and the styles of what loads later.
  const late = [await hold(page, "**/assets/*Menu*.js"), await hold(page, "**/assets/ui*.css")];
  await page.goto(world.url);
  await page.locator(".lib-main .lrow").first().waitFor();
  const buttons = ["Add a canvas or files", "More"].map((name) => page.locator(".lib-top").getByRole("button", { name, exact: true }));
  const looks = () =>
    Promise.all(
      buttons.map((b) =>
        b.evaluate((el) => {
          const { x, y, width, height } = el.getBoundingClientRect();
          const { color, backgroundColor, fontSize } = getComputedStyle(el);
          return { x, y, width, height, color, backgroundColor, fontSize };
        }),
      ),
    );
  const before = await looks();
  await buttons[0]!.click();
  late.forEach((arrives) => arrives());
  await page.getByRole("menuitem", { name: /New canvas/ }).waitFor();
  await page.keyboard.press("Escape");
  await buttons[1]!.click();
  await page.getByRole("menuitem", { name: /Settings/ }).waitFor();
  await page.keyboard.press("Escape");
  await buttons[1]!.blur();
  await page.mouse.move(0, 400);
  expect(await looks()).toEqual(before);
});
