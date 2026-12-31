// Measure before any click on Copy can scroll a clipped receipt into view.
import { expect } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test } from "./world.ts";

test("the one-time invite link keeps Copy inside its card", async ({ page, world }) => {
  await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  await page.goto(`${world.url}/admin/invites`);
  const section = page.getByRole("region", { name: "Invite by link" });
  const make = section.getByRole("button", { name: "Create invite link" });
  await page.setViewportSize({ width: 768, height: 850 });
  const people = section.getByLabel("People");
  await people.fill("12");
  await people.blur();
  // Two digits need space after padding and the number stepper.
  expect
    .soft(await people.evaluate((el) => el.getBoundingClientRect().width / parseFloat(getComputedStyle(el).fontSize)))
    .toBeGreaterThanOrEqual(5);
  await page.setViewportSize({ width: 390, height: 850 });
  await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
  let release!: () => void;
  const pending = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/api/v1/invite-links", async (route) => {
    await pending;
    await route.continue();
  });
  await make.click();
  const gap = await make.locator(".btn-busy").evaluate((bar) => {
    const label = document.createRange();
    label.selectNodeContents(bar.parentElement!.firstChild!);
    return bar.getBoundingClientRect().top - label.getBoundingClientRect().bottom;
  });
  release();
  expect.soft(gap, "progress below the last line").toBeGreaterThanOrEqual(0);
  const copy = section.getByRole("button", { name: "Copy", exact: true });
  await copy.waitFor();
  const address = section.locator("code");
  const visible = await address.evaluate((el) => el.clientWidth / el.parentElement!.clientWidth);
  expect.soft(visible, "space to select the address at 200% text").toBeGreaterThan(0.75);
  for (const width of [390, 768, 1280]) {
    await page.setViewportSize({ width, height: 850 });
    for (const form of [section, page.getByRole("region", { name: "Invite by email" })]) {
      const card = form.locator(".set-form");
      expect.soft(await card.evaluate((el) => el.scrollWidth - el.clientWidth), `clipping at ${width}px and 200%`).toBe(0);
    }
  }
  await page.evaluate(() => (document.documentElement.style.fontSize = ""));
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 850 });
    await page.evaluate(() => document.fonts.ready);
    const bounds = await copy.evaluate((el) => {
      const card = el.closest(".set-cells")!.getBoundingClientRect();
      const button = el.getBoundingClientRect();
      return { left: button.left - card.left, right: card.right - button.right };
    });
    expect.soft(bounds.left, `Copy at ${width}px`).toBeGreaterThanOrEqual(0);
    expect.soft(bounds.right, `Copy at ${width}px`).toBeGreaterThanOrEqual(0);
  }
  const before = await copy.boundingBox();
  await copy.click();
  const copied = section.getByRole("button", { name: "Copied" });
  await copied.waitFor();
  expect((await copied.boundingBox())?.x).toBe(before?.x);
});

test("each recovery code fits on one line with large phone text", async ({ page, world }) => {
  await page.setViewportSize({ width: 390, height: 850 });
  const recovery_codes = ["abcde-fghij", "klmno-pqrst", "uvwxy-zabcd", "efghi-jklmn"];
  // The link is made up: the page asks whether it still has a place before it shows the form.
  await page.route("**/api/v1/invite-links/check", (route) => route.fulfill({ json: {} }));
  await page.route("**/api/v1/invite-links/join", (route) => route.fulfill({ json: { recovery_codes } }));
  await page.goto(`${world.url}/signin/email#token=cz_join_example`);
  await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
  await page.getByLabel("Your name").fill("Bo");
  await page.getByRole("button", { name: "Join as a member" }).click();
  const codes = page.getByRole("list", { name: "Recovery codes" });
  await codes.waitFor();
  await page.evaluate(() => document.fonts.ready);
  for (const code of await codes.getByRole("listitem").all()) {
    expect(
      await code.evaluate(
        (el) => el.scrollWidth <= el.clientWidth && el.clientHeight <= Math.ceil(parseFloat(getComputedStyle(el).lineHeight)),
      ),
    ).toBe(true);
  }
});

test("each recovery code as the server makes them fits on one line", async ({ page, world }) => {
  const recovery_codes = Array.from({ length: 10 }, (_, i) => `wmqwz-mwqzm-wwmqa-qmwzw-mwqwz${"abcdefghij"[i]}`);
  await page.route("**/api/v1/invite-links/check", (route) => route.fulfill({ json: {} }));
  await page.route("**/api/v1/invite-links/join", (route) => route.fulfill({ json: { recovery_codes } }));
  await page.setViewportSize({ width: 390, height: 850 });
  await page.goto(`${world.url}/signin/email#token=cz_join_example`);
  await page.getByLabel("Your name").fill("Bo");
  await page.getByRole("button", { name: "Join as a member" }).click();
  const code = page.getByRole("list", { name: "Recovery codes" }).getByRole("listitem");
  await code.first().waitFor();
  await page.evaluate(() => document.fonts.ready);
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 850 });
    const lines = await code.evaluateAll((all) =>
      all.map((el) => Math.round(el.clientHeight / parseFloat(getComputedStyle(el).lineHeight))),
    );
    expect.soft(lines, `lines at ${width}px`).toEqual(recovery_codes.map(() => 1));
  }
});
