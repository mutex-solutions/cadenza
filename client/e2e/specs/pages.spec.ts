import { randomUUID } from "node:crypto";
import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import type { App } from "../src/app.ts";
import { exampleData } from "../src/seed.ts";

// A version with pages, in a real browser: what sticks, what covers what and where Back lands need a real layout.

// These fixtures replace the thread response. A service worker can take it before page.route does.
test.use({ serviceWorkers: "block" });

const lines = (n: number) => Array.from({ length: n }, (_, i) => `<p>Line ${i + 1} of a long page.</p>`).join("");
const text = (name: string, html: string, more: object = {}) => ({ name, block: "text", label: name, value: { md: "", html }, ...more });

const paged = {
  template: "@pages",
  version: 1,
  slots: [
    text("intro", `${lines(30)}<p>See the <a href="#plan/checks">checks</a>.</p>${lines(30)}`),
    text("steps", lines(40), { heading: "Steps" }),
    text("checks", lines(40), { heading: "Checks", folded: true }),
  ],
  pages: [
    { id: "start", title: "First page", slots: ["intro"] },
    { id: "plan", title: "Second page", slots: ["steps", "checks"] },
  ],
};

/** Opens a seeded artifact whose version came with pages. */
async function openPaged(page: Page, app: App): Promise<void> {
  await page.route("**/api/v1/threads/*", async (route) => {
    const res = await route.fetch();
    const view = await res.json();
    for (const p of view.posts ?? []) p.attachments = [{ index: 0, template: "@pages", version: 1, data: paged }];
    await route.fulfill({ response: res, json: view });
  });
  await app.gotoLibrary();
  await app.open("a1");
  await expect(page.locator(".cz-pagebar")).toBeVisible();
}

const box = async (page: Page, selector: string) => (await page.locator(selector).boundingBox())!;

/** A new artifact of an agent with two open questions, shown with pages. */
async function openPagedWithQuestions(page: Page, app: App, longTitles = false): Promise<string> {
  const ask = JSON.stringify([
    { text: "Ship on Monday?", choices: ["Yes", "No"] },
    { text: "Keep the old logs?", choices: ["Yes", "No"] },
  ]);
  const data = JSON.stringify(await exampleData("plan"));
  // The same post twice would be taken for a retry and return the first artifact, with what a test did to it.
  const args = ["post", "--new", "--title", "Pages and questions", "--template", "plan", "--data", data, "--ask", ask];
  const posted = await app.agent("s1").json<{ thread: string }>([...args, "--retry-id", randomUUID()]);
  await page.route("**/api/v1/threads/*", async (route) => {
    const res = await route.fetch();
    const view = await res.json();
    const data = structuredClone(paged);
    if (longTitles) {
      data.pages[0]!.title = "Đường lên Đà Lạt và những điều cần chuẩn bị";
      data.pages[1]!.title = "Những địa điểm ngắm bình minh trên đường về thành phố Hồ Chí Minh cùng gia đình";
      data.slots[0] = text("intro", "<p>Pack a raincoat.</p>", { heading: "Equipment" });
      view.questions[0].at = { attachment: 0, page: "start" };
      view.questions[1].at = { attachment: 0, page: "plan" };
    }
    for (const p of view.posts ?? []) p.attachments = [{ index: 0, template: "@pages", version: 1, data }];
    await route.fulfill({ response: res, json: view });
  });
  await page.goto(`/a/${posted.thread}`);
  await expect(page.locator(".cz-pagebar")).toBeVisible();
  await expect(page.locator(".cz-qbar")).toBeVisible();
  return posted.thread;
}

/** The page bar sticks right under the question bar, or under the header when no question bar is there. */
async function expectBarsStacked(page: Page): Promise<void> {
  const gap = () =>
    page.evaluate(() => {
      const box = (selector: string) => document.querySelector(selector)?.getBoundingClientRect();
      const questions = box(".cz-qtop");
      const above = questions?.height ? questions.bottom : (box(".page-h, .back-bar")?.bottom ?? 0);
      return Math.round((box(".cz-pagebar")?.top ?? NaN) - above);
    });
  // It stands where it sticks, not where the page starts.
  expect(await page.evaluate(() => scrollY)).toBeGreaterThan(1000);
  await expect.poll(gap).toBe(0);
}

for (const width of [390, 800, 1440]) {
  test.describe(`the page bar under the question bar at ${width} px`, () => {
    test.use({ viewport: { width, height: 844 } });
    const scrollDown = (page: Page) => page.evaluate(() => scrollTo(0, 1500));
    const card = (page: Page) => page.locator("#requests");

    test("follows it when an answer waits, and when the last one is sent", async ({ page, app }) => {
      await openPagedWithQuestions(page, app);
      await scrollDown(page);
      await expectBarsStacked(page);
      for (const n of [1, 2]) {
        if (n > 1) await page.getByRole("button", { name: "Next open question" }).click();
        await card(page).getByRole("radio", { name: "Yes" }).click();
        await card(page).getByRole("button", { name: "Add to queue" }).click();
        await expect(page.locator(".cz-qbar")).toContainText(`${n} waiting`);
        await scrollDown(page);
        await expectBarsStacked(page);
      }
      await page.locator(".cz-qbar").getByRole("button", { name: "Send all" }).click();
      await expect(page.locator(".cz-qbar")).toHaveCount(0, { timeout: 15_000 });
      await scrollDown(page);
      await expectBarsStacked(page);
    });

    test("follows it when another version arrives", async ({ page, app }) => {
      const thread = await openPagedWithQuestions(page, app);
      await scrollDown(page);
      const data = JSON.stringify(await exampleData("plan"));
      await app.agent("s1").json(["post", "--artifact", thread, "--title", "Pages again", "--template", "plan", "--data", data]);
      await expect(page.locator(".cz-newer")).toBeVisible();
      await expectBarsStacked(page);
    });

    test("follows it when the text size or the window's width changes", async ({ page, app }) => {
      await openPagedWithQuestions(page, app);
      await scrollDown(page);
      await page.evaluate(() => (document.documentElement.dataset.textSize = "l"));
      await scrollDown(page);
      await expectBarsStacked(page);
      for (const other of [1440, 800, 390, width]) {
        await page.setViewportSize({ width: other, height: 844 });
        await scrollDown(page);
        await expectBarsStacked(page);
      }
    });
  });
}

// A request that is still under way when a test ends is nobody's failure.
test.afterEach(({ page }) => page.unrouteAll({ behavior: "ignoreErrors" }));

for (const width of [390, 1440]) {
  test.describe(`a version with pages at ${width} px`, () => {
    test.use({ viewport: { width, height: 844 } });

    test("the bar covers nothing and stays on screen", async ({ page, app }) => {
      await openPaged(page, app);
      const bar = await box(page, ".cz-pagebar");
      const title = await box(page, ".cz-page:not([hidden]) .cz-page-title");
      expect(title.y).toBeGreaterThanOrEqual(bar.y + bar.height);
      await page.evaluate(() => scrollTo(0, 1500));
      await expect(page.locator(".cz-pagebar")).toBeInViewport();
    });

    test("with questions, the page bar sticks under the question bar", async ({ page, app }) => {
      await openPagedWithQuestions(page, app);
      await page.evaluate(() => scrollTo(0, 1500));
      await expect(page.locator(".cz-pagebar")).toBeInViewport();
      await expect(page.locator(".cz-qbar")).toBeInViewport();
      await expect
        .poll(async () => {
          const [questions, pages] = [await box(page, ".cz-qbar"), await box(page, ".cz-pagebar")];
          return pages.y - (questions.y + questions.height);
        })
        .toBeGreaterThanOrEqual(-0.5);
    });

    test("the browser's Back returns to the exact place", async ({ page, app }) => {
      await openPaged(page, app);
      const link = page.locator('a[data-go="plan/checks"]').first();
      await link.evaluate((el) => el.scrollIntoView({ block: "center" }));
      const before = (await link.boundingBox())!.y;
      await link.click();
      await expect(page.locator('[data-page="plan"]')).toBeVisible();
      await page.goBack();
      await expect(page.locator('[data-page="start"]')).toBeVisible();
      await expect.poll(async () => Math.abs((await link.boundingBox())!.y - before)).toBeLessThan(3);
    });

    test("a double click on Back stays in the artifact", async ({ page, app }) => {
      await openPaged(page, app);
      const at = new URL(page.url()).pathname;
      await page.locator('a[data-go="plan/checks"]').first().click();
      await expect(page.locator('[data-page="plan"]')).toBeVisible();
      await page.getByRole("button", { name: "‹ Back" }).evaluate((b: HTMLElement) => (b.click(), b.click()));
      await expect(page.locator('[data-page="plan"]')).toBeHidden();
      expect(new URL(page.url()).pathname).toBe(at);
      await expect(page.locator('[data-page="start"]')).toBeVisible();
    });
  });
}

test.describe("beside long titles", () => {
  // The page is served from this test, and a service worker would ask the server itself.
  test.use({ serviceWorkers: "block" });

  test("page questions and comment buttons stay inside the column beside long titles", async ({ page, app }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openPagedWithQuestions(page, app, true);
    const send = page.locator(".cz-page:visible .cz-send button[type=submit]");
    await expect(send).toBeVisible();
    const track = page.locator(".cz-track");
    const comment = page.locator(".cz-page:visible .cz-comment").first();
    for (const width of [390, 320]) {
      await page.setViewportSize({ width, height: 844 });
      if (width === 320)
        await page.evaluate(() => {
          document.documentElement.style.fontSize = "32px";
        });
      expect.soft(await track.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
      for (const control of [send, comment]) {
        expect.soft(await control.evaluate((el) => el.getBoundingClientRect().right)).toBeLessThanOrEqual(width);
      }
    }
    await page.setViewportSize({ width: 390, height: 844 });
    await comment.click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toHaveAccessibleName(/Equipment, page Đường/);
    expect.soft(await dialog.locator("h2").innerText()).toBe("Equipment");
    const background = (el: Element) => getComputedStyle(el).backgroundColor;
    expect.soft(await dialog.locator(".cz-clip").evaluate(background)).not.toBe(await dialog.evaluate(background));
    await page.keyboard.press("Escape");
  });
});
