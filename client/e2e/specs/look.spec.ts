import type { Page } from "@playwright/test";
import { expect, guideCase } from "../src/fixtures.ts";

// Test guide group "Look" (design/test-guide.html).

/** WCAG contrast ratio of the body text against its background. */
function bodyContrast(page: Page): Promise<number> {
  return page.evaluate(() => {
    const rgb = (c: string) => (c.match(/[\d.]+/g) ?? ["0", "0", "0"]).slice(0, 3).map(Number);
    const lum = (c: number[]) =>
      c
        .map((v) => v / 255)
        .map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
        .reduce((a, v, i) => a + v * [0.2126, 0.7152, 0.0722][i]!, 0);
    const s = getComputedStyle(document.body);
    const [a, b] = [lum(rgb(s.color)), lum(rgb(s.backgroundColor))].sort((x, y) => y - x);
    return (a! + 0.05) / (b! + 0.05);
  });
}

guideCase("look-schemes", "Every scheme, light and dark", ["library", "look"], async ({ app, page }) => {
  await app.gotoLibrary();
  await app.moreMenu("Theme");
  for (const mode of ["Light", "Dark"]) {
    await app.menu.getByRole("menuitemradio", { name: mode, exact: true }).click();
    const schemes = app.menu.getByRole("menuitemradio").filter({ hasNotText: /^(Light|Dark|Auto)$/ });
    for (const scheme of await schemes.all()) {
      await scheme.click();
      expect(await bodyContrast(page)).toBeGreaterThanOrEqual(4.5);
    }
  }
  await page.keyboard.press("Escape");
});

guideCase("look-text", "Text size", ["settings", "look", "library"], async ({ app, page }) => {
  const sizes: number[] = [];
  for (const size of ["Small", "Default", "Large"]) {
    await app.settings("text-size");
    await page.getByRole("radio", { name: size }).check();
    await app.gotoLibrary();
    sizes.push(await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).fontSize)));
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
    expect(overflow).toBe(false);
  }
  expect(sizes[0]).toBeLessThan(sizes[1]!);
  expect(sizes[1]).toBeLessThan(sizes[2]!);
  await app.settings("text-size");
  await page.getByRole("radio", { name: "Default" }).check();
});

guideCase("look-fonts", "Fonts", ["artifact", "canvas", "look"], async ({ app, page }) => {
  await app.open("u1");
  // Theme is in the library's ⋯ (in the sidebar here); the artifact's ⋯ has none (web-theme).
  await app.sidebar.getByRole("button", { name: "More", exact: true }).click();
  await app.menuItem("Theme");
  const fonts = app.menu.getByRole("menuitemradio", { name: /\+|JetBrains/ });
  await expect(fonts).toHaveCount(4);
  for (const f of await fonts.all()) {
    await f.click();
    const family = await page.evaluate(() => getComputedStyle(document.body).fontFamily);
    expect(family.length).toBeGreaterThan(0);
  }
});
