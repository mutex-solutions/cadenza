// Measure the seeded controls in a real browser after the fonts settle.
import { expect } from "@playwright/test";
import { canvasText } from "../canvas.ts";
import { sessionCookie } from "../owner.ts";
import { test } from "./world.ts";

test("library headings and access rules stay on one line", async ({ page, world }) => {
  const { url, token, ids } = world;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  // The headings of computers stand by client only; by date the library has days.
  await page.addInitScript(() => localStorage.setItem("cadenza.groupBy", "client"));
  await page.setViewportSize({ width: 412, height: 915 });
  // Who is offline goes by the server's clock, so the computers were last heard three hours ago.
  await page.route("**/api/v1/machines", async (route) => {
    const response = await route.fetch();
    const body = (await response.json()) as { machines: { last_seen_at: number }[] };
    for (const m of body.machines) m.last_seen_at -= 3 * 60 * 60_000;
    await route.fulfill({ response, json: body });
  });
  await page.goto(url);
  await page.locator(".mach .mstate").filter({ hasText: "offline" }).first().waitFor();
  await page.evaluate(() => document.fonts.ready);
  // What waits has a line of its own under the heading, right below and starting where the heading starts.
  for (const selector of [".mach .fold > :not(.waits, .mdot)", ".mach .waits", ".sess-h .repo"]) {
    const heights = await page
      .locator(selector)
      .evaluateAll((rows) => rows.map((row) => row.getBoundingClientRect().height / parseFloat(getComputedStyle(row).fontSize)));
    expect(heights.length).toBeGreaterThan(0);
    expect.soft(Math.max(...heights), selector).toBeLessThan(2);
  }
  const headings = await page.locator(".mach .fold").evaluateAll((rows) =>
    rows.map((row) => {
      const words = Array.from(row.querySelectorAll<HTMLElement>("span:not(.waits)"));
      const boxes = words.map((el) => el.getBoundingClientRect());
      const waits = row.querySelector(".waits")!.getBoundingClientRect();
      return {
        title: words[0]!.textContent,
        oneLine: Math.max(...boxes.map((b) => b.top)) < Math.min(...boxes.map((b) => b.bottom)),
        cut: words.filter((el) => el.scrollWidth > el.clientWidth).map((el) => el.textContent),
        indent: Math.round(waits.left - row.getBoundingClientRect().left),
        below: waits.top - boxes[0]!.bottom > -1 && waits.top - boxes[0]!.bottom < 4,
      };
    }),
  );
  expect(headings.map((h) => h.title)).toEqual(expect.arrayContaining(["macbook", "Shared with you"]));
  for (const h of headings) expect.soft(h).toEqual({ title: h.title, oneLine: true, cut: [], indent: 0, below: true });
  await page.goto(`${url}/a/${ids.u5}`);
  const rule = page.locator(".cz-access-line span");
  await rule.waitFor();
  await page.evaluate(() => document.fonts.ready);
  expect(await rule.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  expect(await rule.evaluate((el) => el.clientHeight / parseFloat(getComputedStyle(el).fontSize))).toBeLessThan(2);
});

test("group choices fit inside the desktop library", async ({ page, world }) => {
  const { url, token } = world;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.setViewportSize({ width: 1280, height: 850 });
  await page.goto(url);
  await page.getByRole("button", { name: /^Group by/ }).click();
  await page.getByRole("menu").waitFor();
  expect(await page.locator(".lib-main").evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
});

test("canvas and draft load attachments without exposing internal URLs to the browser", async ({ page, world }) => {
  const { url, token, ids } = world;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  const errors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") errors.push(msg.text());
  });
  await page.goto(`${url}/a/${ids.u1}`);
  await expect(page.locator(".cz-art img.cz-inline-img").first()).toHaveJSProperty("naturalWidth", 640);
  await expect(page.locator(".cz-art").getByRole("link", { name: "copy-deck-3p.pdf" }).first()).toBeVisible();
  // The page it is written on draws the picture too.
  await page.getByRole("button", { name: "Edit", exact: true }).first().click();
  await expect(canvasText(page).locator("img.md-picture").first()).toHaveJSProperty("naturalWidth", 640);
  expect.soft(errors.filter((e) => e.includes("cadenza-file:"))).toEqual([]);
});

test("invalid form entries produce feedback without failed network requests", async ({ page, world }) => {
  const { url, token } = world;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  const errors: string[] = [];
  page.on("response", (r) => {
    if (r.status() >= 400) errors.push(`${r.status()} ${new URL(r.url()).pathname}`);
  });
  page.on("pageerror", (err) => errors.push(err.message));
  await page.goto(`${url}/settings/people`);
  await page.getByRole("button", { name: "Change your @name" }).click();
  const handle = page.getByRole("dialog").getByRole("textbox");
  await handle.fill("Bad Handle!");
  await handle.press("Enter");
  await expect(page.getByRole("alert").filter({ hasText: "lowercase" })).toBeVisible();
  await page.goto(`${url}/admin/invites`);
  await page.getByLabel("Email", { exact: true }).fill("mai@");
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "email address" })).toBeVisible();
  await page.goto(`${url}/a/${world.ids.a7}?do=share`);
  await page.getByLabel("Email or @name").fill("hello world");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(page.getByRole("list", { name: "People added" }).filter({ hasText: "Not an @name" })).toBeVisible();
  for (const path of ["report", "report/counter"]) {
    await page.goto(`${url}/${path}`);
    await page.locator("form button[type=submit]").click();
    await expect(page.locator('form [role="alert"]')).toBeVisible();
  }
  expect(errors).toEqual([]);
});

// Text that inherits its colour must not lag behind a new mode: it would sit dark on dark for a moment, or for good.
test("with reduced motion, a new colour mode reaches inherited text at once", async ({ page, world }) => {
  const { url, token } = world;
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.emulateMedia({ reducedMotion: "reduce", colorScheme: "light" });
  await page.goto(`${url}/admin/signin`);
  await page.locator("h1.set-title").waitFor();
  const [light, dark] = await page.locator("h1.set-title").evaluate((title) => {
    const before = getComputedStyle(title).color;
    document.documentElement.setAttribute("data-mode", "dark");
    return [before, getComputedStyle(title).color];
  });
  expect(dark).not.toBe(light);
});
