// Looks that broke only in one place: the canvas editor opened by its address (nothing else has loaded a stylesheet for
// it first), a Settings dialog on a scrolled small screen, and a table in a question.
import type { Locator } from "@playwright/test";
import { canvasText, writeCanvas } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

const sidePadding = (card: Locator) =>
  card.getByRole("cell", { name: "Payments team" }).evaluate((el) => parseFloat(getComputedStyle(el).paddingLeft));

test("a canvas opened by its address shows a quote, code and a heading as such while you write", async ({ page }) => {
  await page.goto("/new");
  await writeCanvas(page, "Looks\n\n## A heading\n\n> Said before\n\n`let a = 1`\n\nPlain words.");
  const text = canvasText(page);
  await expect(text.locator(".md-quote")).toHaveCSS("border-left-width", "3px");
  await expect(text.locator(".md-inline-code")).toHaveCSS("font-family", /mono/i);
  await expect(text.locator(".md-h2")).toHaveCSS("font-weight", "700");
  await expect(text.locator(".cm-line", { hasText: "Plain words." })).not.toHaveCSS("font-family", /mono/i);
});

test("key hints have 4.5:1 contrast, on the picked line and the others", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout tests/).first()).toBeVisible();
  await page.keyboard.press(":");
  await expect(page.locator(".cmd-r kbd").first()).toBeVisible();
  for (const mode of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: mode });
    await expect(page.locator("html")).toHaveAttribute("data-mode", mode);
    const ratios = await page.locator(".cmd-r kbd").evaluateAll((keys) => {
      const ctx = document.createElement("canvas").getContext("2d")!;
      const luminance = (color: string) => {
        ctx.fillStyle = color;
        ctx.fillRect(0, 0, 1, 1);
        const rgb = [...ctx.getImageData(0, 0, 1, 1).data].map((n) => n / 255);
        const [r, g, b] = rgb.map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
        return 0.2126 * r! + 0.7152 * g! + 0.0722 * b! + 0.05;
      };
      return keys.map((k) => {
        const [fg, bg] = [luminance(getComputedStyle(k).color), luminance(getComputedStyle(k).backgroundColor)];
        return Math.max(fg, bg) / Math.min(fg, bg);
      });
    });
    expect(ratios.length).toBeGreaterThan(1);
    expect(Math.min(...ratios), mode).toBeGreaterThanOrEqual(4.5);
  }
});

test("a Settings dialog opened from the end of a scrolled page is in view", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 600 });
  await page.goto("/settings/clients");
  const pair = page.getByRole("button", { name: /Pair a CLI/ }).first();
  await expect(pair).toBeVisible();
  await page.evaluate(() => {
    document.body.style.paddingBottom = "1000px"; // long enough to scroll whatever this server has
    window.scrollTo(0, 400);
  });
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(300);
  await pair.dispatchEvent("click");
  const dialog = page.getByRole("dialog", { name: "Pair a CLI" });
  await expect(dialog).toBeVisible();
  const box = () => dialog.evaluate((el) => ({ top: el.getBoundingClientRect().top, bottom: el.getBoundingClientRect().bottom }));
  await expect.poll(async () => Math.round((await box()).bottom)).toBe(600);
  expect((await box()).top).toBeGreaterThanOrEqual(0);
});

test("a table in a question has space between its columns, before and after the answer", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("question-table", {
    session: "s1",
    title: "Question with a table",
    template: "progress",
    ask: { text: "Which day?\n\n| Team | Day |\n|---|---|\n| Payments team | 3 January |", choices: [] },
  });
  const question = cadenza.seed.questions["question-table"];
  await page.goto(`/a/${id}`);
  const open = page.locator(`#ask-${question}`);
  await expect.poll(() => sidePadding(open)).toBeGreaterThan(8);
  await open.getByRole("textbox", { name: "Your answer" }).fill("That one");
  await open.getByRole("button", { name: "Send" }).click();
  const answered = page.locator(`#answered-${question}`);
  await expect(answered.getByRole("cell", { name: "Payments team" })).toBeVisible();
  await expect.poll(() => sidePadding(answered)).toBeGreaterThan(8);
});
