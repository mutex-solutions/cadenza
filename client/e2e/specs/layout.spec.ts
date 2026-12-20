import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";

// Layout fixes from the v0.2.7 web QA (F-3, F-5, F-9): nothing scrolls the page sideways, Markdown tables are
// tables, the options template stacks its cards at 390, and the sidebar's machine heading stays on one line.

const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

test("a long unbroken word wraps and a Markdown table is a table (F-3)", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("f3", {
    session: "s1",
    title: "Long words",
    template: "progress",
    data: { summary: `Start ${"x".repeat(400)} end.\n\n| a | b |\n|---|---|\n| 1 | 2 |` },
  });
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 800 });
    await page.goto(`/a/${id}`);
    await expect(page.locator(".cz-body table th").first()).toHaveText("a");
    expect(await sideways(page), `at ${width}`).toBeLessThanOrEqual(0);
  }
});

test("the options template stacks its cards at 390 (F-5)", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("f5", {
    session: "s3",
    title: "Options at 390",
    template: "options",
    data: {
      question: "Which database should the trial use?",
      options: [
        { title: "SQLite", text: "One file next to the binary.", pros: ["Zero setup"], cons: ["Needs a migration path to Postgres"] },
        { title: "Embedded Postgres", text: "Download and run Postgres.", pros: ["Same as production"], cons: ["150 MB download"] },
      ],
    },
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${id}`);
  const card = page.locator(".cz-body .cz-choice").first();
  await expect(card.locator(".cz-cons")).toBeVisible();
  const [box, against] = await Promise.all([card.boundingBox(), card.locator(".cz-cons").boundingBox()]);
  expect(against!.x + against!.width).toBeLessThanOrEqual(box!.x + box!.width + 1);
  expect(await card.evaluate((el) => getComputedStyle(el).display)).toBe("block");
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test("the sidebar's machine heading is one line, without the ## glyph (F-9)", async ({ app }) => {
  await app.open("a1");
  const heading = app.sidebar.locator(".mach .fold").first();
  await expect(heading).toBeVisible();
  const box = await heading.boundingBox();
  expect(box!.height).toBeLessThan(28);
  expect(await heading.evaluate((el) => getComputedStyle(el, "::before").content)).toBe("none");
});
