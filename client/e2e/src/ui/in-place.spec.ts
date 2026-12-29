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
  await page.getByRole("button", { name: "Test all devices" }).click();
  const gaps = await page.locator(".set-cells + .error").evaluate((line) => {
    const at = (el: Element) => el.getBoundingClientRect();
    return [at(line).top - at(line.previousElementSibling!).bottom, at(line.nextElementSibling!).top - at(line).bottom];
  });
  for (const gap of gaps) expect(gap).toBeGreaterThanOrEqual(8);
});

test("a row's sign of who can read it is 16 px, and its agent has a face at one pixel per pixel", async ({ page, world }) => {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    for (const width of [1280, 390]) {
      await page.setViewportSize({ width, height: 850 });
      await open(page, world, "/");
      const sign = page.locator(".lib-main .see", { hasText: "Agents on vm0" }).first().locator("svg");
      // The rows are hidden, and 0 px wide, until the share requests above them are answered.
      await expect(sign).toBeVisible();
      expect.soft(await sign.evaluate((el) => el.getBoundingClientRect().width), `size, ${colorScheme}, ${width}px`).toBe(16);
      // Drawn alone on whole pixels: a line through its eyes meets the head's side, both eyes and the other side.
      const strokes = await sign.evaluate(async (el) => {
        const svg = el.cloneNode(true) as SVGElement;
        svg.setAttribute("xmlns", "http://www.w3.org/2000/svg");
        svg.setAttribute("width", "16");
        svg.setAttribute("height", "16");
        const picture = new Image();
        picture.src = `data:image/svg+xml,${encodeURIComponent(svg.outerHTML)}`;
        await picture.decode();
        const ctx = new OffscreenCanvas(16, 16).getContext("2d")!;
        ctx.drawImage(picture, 0, 0, 16, 16);
        const rows = Array.from({ length: 16 }, (_, y) =>
          Array.from({ length: 10 }, (_, x) => ctx.getImageData(x + 6, y, 1, 1).data[3]! > 128),
        );
        return Math.max(...rows.map((row) => row.filter((on, x) => on && !row[x - 1]).length));
      });
      expect.soft(strokes, `face, ${colorScheme}, ${width}px`).toBe(4);
    }
  }
});

test("the rows under Allow again stay after the press, and a second click opens none of them", async ({ page, world }) => {
  const email = "mai@example.com";
  let stopped = true;
  await page.route("**/api/v1/me", async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: { ...(await answer.json()), email } });
  });
  await page.route("**/api/v1/account/invites-stopped", (route) => route.fulfill({ json: stopped ? { email } : {} }));
  await page.route("**/api/v1/account/invites-allow", (route) => {
    stopped = false;
    return route.fulfill({ json: {} });
  });
  for (const width of [1280, 390]) {
    stopped = true;
    await page.setViewportSize({ width, height: 850 });
    await open(page, world, "/settings/account");
    await page.addStyleTag({ content: "html { font-size: 200% !important }" });
    const allow = page.getByRole("button", { name: "Allow again" });
    await allow.scrollIntoViewIfNeeded();
    const log = page.getByRole("button", { name: /^Security log/ });
    const before = (await log.boundingBox())!.y;
    const at = (await allow.boundingBox())!;
    await page.mouse.click(at.x + at.width / 2, at.y + at.height / 2);
    await expect(page.getByText(`Invites to ${email} are allowed again`)).toBeVisible();
    expect((await log.boundingBox())!.y, `at ${width}px`).toBeGreaterThanOrEqual(before);
    await page.mouse.click(at.x + at.width / 2, at.y + at.height / 2);
    await expect(page.getByRole("dialog"), `at ${width}px`).toHaveCount(0);
  }
});
