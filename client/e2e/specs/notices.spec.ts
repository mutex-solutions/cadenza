import { join } from "node:path";
import type { Locator, Page } from "@playwright/test";
import { openPost, postAsking } from "../src/ask.ts";
import { expect, test } from "../src/fixtures.ts";
import { tabKey } from "../src/keyboard.ts";

// Notices that come by themselves lie over the page: it stays where it was when they come and when they go.
// The notice is held back until the library is drawn, which is when they used to push it down.

// A service worker can fetch the notice's file itself, past the hold on it below.
test.use({ serviceWorkers: "block" });

/** Set to a folder to keep a picture of each notice. */
const pictures = process.env.CADENZA_E2E_PICTURES;

const passkey = (page: Page) => page.getByRole("region", { name: "Add a passkey" });
const agents = (page: Page) => page.getByRole("region", { name: "Agents can now publish" });

/** Answers a call with what the server says and more, once release is called. */
async function hold(page: Page, url: string, more: object): Promise<() => void> {
  let release = () => {};
  const held = new Promise<void>((done) => (release = done));
  await page.route(url, async (route) => {
    const response = await route.fetch();
    const body = (await response.json()) as object;
    await held;
    await route.fulfill({ response, json: { ...body, ...more } });
  });
  return release;
}

// Who is signed in is known before anything is drawn. Hold the shared file that now carries the notice.
async function askPasskey(page: Page): Promise<() => void> {
  (await hold(page, "**/api/v1/me", { needs_passkey: true }))();
  let release = () => {};
  const held = new Promise<void>((done) => (release = done));
  await page.route("**/assets/behindRows-*.js", async (route) => {
    await held;
    await route.continue();
  });
  return release;
}
async function tellAgents(page: Page): Promise<() => void> {
  await page.route("**/api/v1/agent-publishing/seen", (route) => route.fulfill({ json: {} }));
  const hosts = [{ id: "h1", name: "Mutex", url: "https://mutex.test", agents_may_publish: true }];
  return hold(page, "**/api/v1/agent-publishing", { on: true, notice: true, hosts });
}

async function openLibrary(page: Page): Promise<void> {
  await page.goto("/");
  await expect(page.locator("[data-row]").first()).toBeVisible();
  // Rows ease in; where they end is what is measured.
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** Where the page's bar, title and rows are on screen, and how far it is scrolled. */
const places = (page: Page) =>
  page.evaluate(() => ({
    scrolled: scrollY,
    tops: [...document.querySelectorAll(".lib-top, .lib-main h1, .lib-main .search-in, [data-row]")]
      .slice(0, 8)
      .map((el) => Math.round(el.getBoundingClientRect().top)),
  }));

async function box(at: Locator) {
  const b = await at.boundingBox();
  if (!b) throw new Error("not on screen");
  return b;
}

const NOTICES = [
  { name: "passkey", start: askPasskey, on: passkey, end: "Not now" },
  { name: "agents", start: tellAgents, on: agents, end: "OK" },
];

for (const width of [1440, 390]) {
  for (const colorScheme of ["light", "dark"] as const) {
    test.describe(`${width}px, ${colorScheme}`, () => {
      test.use({ viewport: { width, height: 844 }, colorScheme });

      for (const { name, start, on, end } of NOTICES) {
        for (const scrolled of [0, 120]) {
          test(`the ${name} notice comes and goes without moving the page, scrolled ${scrolled}`, async ({ page }) => {
            const release = await start(page);
            await openLibrary(page);
            await page.evaluate((y) => scrollTo(0, y), scrolled);
            await expect(on(page)).toHaveCount(0);
            const before = await places(page);
            expect(before.scrolled).toBe(scrolled);
            const focused = await page.evaluateHandle(() => document.activeElement);

            release();
            await expect(on(page)).toBeVisible();
            expect(await places(page)).toEqual(before);
            expect(await page.evaluate((el) => document.activeElement === el, focused)).toBe(true);
            const b = await box(on(page));
            expect(b.x).toBeGreaterThanOrEqual(0);
            expect(b.x + b.width).toBeLessThanOrEqual(width);
            expect(b.y + b.height).toBeLessThanOrEqual(844);
            if (pictures) await page.screenshot({ path: join(pictures, `${name}-${width}-${colorScheme}-${scrolled}.png`) });

            await on(page).getByRole("button", { name: end }).click();
            await expect(on(page)).toHaveCount(0);
            expect(await places(page)).toEqual(before);
          });
        }
      }
    });
  }
}

for (const width of [1440, 900, 390]) {
  test.describe(`${width}px`, () => {
    test.use({ viewport: { width, height: 844 } });

    test("a message with Undo is never under a notice, which comes back after it", async ({ page, app }) => {
      (await askPasskey(page))();
      await openLibrary(page);
      await expect(passkey(page)).toBeVisible();
      await app.rowMenu(/Checkout tests/, "Star");
      const toast = app.toast(/Starred/);
      await expect(toast).toBeVisible();
      if (await passkey(page).isVisible()) {
        const [note, said] = [await box(passkey(page)), await box(toast)];
        expect(said.x + said.width).toBeLessThanOrEqual(note.x);
      }
      if (pictures) await page.screenshot({ path: join(pictures, `with-toast-${width}.png`) });
      await toast.getByRole("button", { name: "Undo" }).click();
      await expect(toast).toHaveCount(0, { timeout: 15_000 });
      await expect(passkey(page)).toBeVisible();
    });

    test("the end of the library can be read above a notice", async ({ page }) => {
      (await askPasskey(page))();
      await openLibrary(page);
      await expect(passkey(page)).toBeVisible();
      await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight));
      const [row, note] = [await box(page.locator("[data-row]").last()), await box(passkey(page))];
      const beside = row.x + row.width <= note.x;
      expect(beside || row.y + row.height <= note.y).toBe(true);
    });
  });
}

test("the passkey notice waits while an artifact is open", async ({ page, app }) => {
  (await askPasskey(page))();
  await openLibrary(page);
  await expect(passkey(page)).toBeVisible();
  await app.row(/Checkout tests/).click();
  await expect(page.getByRole("heading", { level: 1, name: /Checkout tests/ })).toBeVisible();
  await expect(passkey(page)).toHaveCount(0);
  await page.goBack();
  await expect(passkey(page)).toBeVisible();
});

test("one notice at a time: the passkey waits until the one about agents is answered", async ({ page }) => {
  (await askPasskey(page))();
  (await tellAgents(page))();
  await openLibrary(page);
  await expect(agents(page)).toBeVisible();
  await expect(page.getByText("Add a passkey: it's the safest way")).toBeAttached();
  await expect(passkey(page)).toBeHidden();
  await agents(page).getByRole("button", { name: "OK" }).click();
  await expect(passkey(page)).toBeVisible();
});

test("the passkey notice is reached with Tab, and a dialog lies over it", async ({ page, app }) => {
  (await askPasskey(page))();
  await openLibrary(page);
  const later = passkey(page).getByRole("button", { name: "Not now", exact: true });
  await expect(later).toBeVisible();
  await expect(async () => {
    await page.keyboard.press(tabKey(page));
    await expect(later).toBeFocused({ timeout: 50 });
  }).toPass({ intervals: [0] });
  await page.evaluate(() => (document.activeElement as HTMLElement).blur());
  await app.key("?");
  await expect(app.dialog()).toBeVisible();
  const covered = await later.evaluate((el) => {
    const b = el.getBoundingClientRect();
    return !el.contains(document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2));
  });
  expect(covered).toBe(true);
});

// By design the line about a newer version is part of the bar over the text. It must not move what you are reading.
test("a newer version's line doesn't move the text you are reading", async ({ page, app }) => {
  const questions = ["Ship on Monday?", "Keep the old logs?"].map((text) => ({ text, choices: ["Yes", "No"] }));
  const { thread } = await postAsking(app, questions);
  await page.setViewportSize({ width: 390, height: 600 });
  await openPost(page, { thread });
  await expect(page.locator(".cz-qbar")).toBeVisible();
  await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight / 2));
  const read = page.locator(".cz-body :is(p, li, h2, h3)");
  const seen = await read.evaluateAll((all) => all.findIndex((el) => el.getBoundingClientRect().top > 250));
  const before = (await box(read.nth(seen))).y;
  await postAsking(app, [], { artifact: thread, title: "Webhook outage again" });
  await expect(page.locator(".cz-newer")).toBeVisible();
  expect(Math.abs((await box(read.nth(seen))).y - before)).toBeLessThanOrEqual(1);
});
