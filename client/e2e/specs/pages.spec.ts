import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import type { App } from "../src/app.ts";
import { exampleData } from "../src/seed.ts";

// A version with pages, in a real browser: what sticks, what covers what and where Back lands need a real layout.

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
async function openPagedWithQuestions(page: Page, app: App): Promise<void> {
  const ask = JSON.stringify([
    { text: "Ship on Monday?", choices: ["Yes", "No"] },
    { text: "Keep the old logs?", choices: ["Yes", "No"] },
  ]);
  const data = JSON.stringify(await exampleData("plan"));
  const posted = await app
    .agent("s1")
    .json<{ thread: string }>(["post", "--new", "--title", "Pages and questions", "--template", "plan", "--data", data, "--ask", ask]);
  await page.route("**/api/v1/threads/*", async (route) => {
    const res = await route.fetch();
    const view = await res.json();
    for (const p of view.posts ?? []) p.attachments = [{ index: 0, template: "@pages", version: 1, data: paged }];
    await route.fulfill({ response: res, json: view });
  });
  await page.goto(`/a/${posted.thread}`);
  await expect(page.locator(".cz-pagebar")).toBeVisible();
  await expect(page.locator(".cz-qbar")).toBeVisible();
}

for (const width of [390, 1440]) {
  test.describe(`a version with pages at ${width} px`, () => {
    // A service worker would fetch the artifact itself, past the route above.
    test.use({ viewport: { width, height: 844 }, serviceWorkers: "block" });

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
