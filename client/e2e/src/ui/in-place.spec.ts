// What changes on a screen changes in its place: no button moves away under the pointer, no line touches the next card.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test, type World } from "./world.ts";

const top = async (page: Page, name: RegExp | string) =>
  Math.round((await page.getByRole("dialog").getByRole("button", { name }).boundingBox())!.y);

async function open(page: Page, { url, token }: World, path: string) {
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.goto(url + path);
  await page.evaluate(() => document.fonts.ready);
}

test("the welcome box keeps its buttons in place when the computer is paired", async ({ page, empty }) => {
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 850 });
    const seen: number[] = [];
    for (const machines of [[], [{ id: "m_1", name: "vm-03", last_seen_at: Date.now() }]]) {
      await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { machines } }));
      await open(page, empty, "/");
      await expect(page.getByRole("status").filter({ hasText: machines.length ? /^Your CLI is paired/ : /^Read what/ })).toBeVisible();
      seen.push(await top(page, /^Pair /));
      await page.unroute("**/api/v1/machines");
    }
    expect(Math.abs(seen[1]! - seen[0]!), `at ${width}px`).toBeLessThanOrEqual(1);
  }
});

test("why notifications can't be turned on stands apart from the cards around it", async ({ page, world }) => {
  await page.addInitScript(() => {
    Object.defineProperty(Notification, "permission", { get: () => "denied" });
    Notification.requestPermission = async () => "denied";
  });
  await open(page, world, "/settings/notifications");
  await page.getByRole("button", { name: "Send a test" }).click();
  const gaps = await page.locator(".set-cells + .error").evaluate((line) => {
    const at = (el: Element) => el.getBoundingClientRect();
    return [at(line).top - at(line.previousElementSibling!).bottom, at(line.nextElementSibling!).top - at(line).bottom];
  });
  for (const gap of gaps) expect(gap).toBeGreaterThanOrEqual(8);
});
