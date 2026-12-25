// Looks that broke only in one place: the canvas editor opened by its address (nothing else has loaded a stylesheet for
// it first), a Settings dialog on a scrolled small screen, and a table in a question.
import type { Locator } from "@playwright/test";
import { makeCanvas } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

const sidePadding = (card: Locator) =>
  card.getByRole("cell", { name: "Payments team" }).evaluate((el) => parseFloat(getComputedStyle(el).paddingLeft));

test("Preview shows a table, a quote and code as the published canvas does", async ({ page }) => {
  await page.goto("/new");
  await page.getByRole("textbox", { name: "Body" }).fill("| A | B |\n|---|---|\n| one | two |\n\n> Said before\n\n```\nlet a = 1\n```");
  await page.getByRole("tab", { name: "Preview" }).click();
  await expect(page.getByRole("cell", { name: "one" })).toHaveCSS("border-top-width", "1px");
  await expect(page.getByRole("columnheader", { name: "A" })).not.toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
  await expect(page.getByRole("blockquote")).toHaveCSS("border-left-width", "3px");
});

test("Preview shows code in a monospace font, also in a style whose own font is not", async ({ cadenza, page }) => {
  // Reading a canvas first loads the viewer's styles, which name a font that Preview has to give.
  await page.goto(`/a/${await makeCanvas(cadenza.owner.client, "Code font", "```\nlet a = 1\n```\n\n| A |\n|---|\n| one |")}`);
  const studio = () => page.evaluate(() => (document.documentElement.dataset.style = "studio"));
  const code = (where: string) => page.locator(`${where} pre`);
  await expect(code(".post-summary")).toBeVisible();
  await studio();
  await expect(code(".post-summary")).toHaveCSS("font-family", /mono/i);
  await page.keyboard.press("e");
  await expect(page.getByRole("textbox", { name: "Body" })).toBeEnabled();
  await page.getByRole("tab", { name: "Preview" }).click();
  await studio();
  await expect(page.locator("body")).not.toHaveCSS("font-family", /mono/i);
  await expect(code(".cz-md")).toHaveCSS("font-family", /mono/i);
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

test("Publish looks like a button", async ({ page }) => {
  await page.goto("/new");
  await page.getByRole("textbox", { name: "Body" }).fill("Text");
  const publish = page.getByRole("button", { name: "Publish" });
  await expect(publish).toBeEnabled();
  await expect(publish).not.toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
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
