// A file of an artifact whose link gets no answer: the page says so, asks again by itself and lets the reader ask. It
// runs in Chromium, Firefox and WebKit, as where the keys are after a press depends on the engine.
import type { Page } from "@playwright/test";
import type { App } from "../src/app.ts";
import { expect, test } from "../src/fixtures.ts";
import { sessions } from "../src/scenario.ts";
import { axeProblems } from "../src/ui/axe.ts";

// Playwright can't hold back what a service worker asks for in WebKit.
test.use({ serviceWorkers: "block" });

const LINKS = /\/api\/v1\/files\/[0-9a-f]{64}/;
const SAID = "Can't load this page right now.";

async function post(app: App, files: Record<string, string>): Promise<string> {
  const machine = app.agentMachine("s1");
  const paths = [];
  for (const [name, words] of Object.entries(files)) paths.push(await machine.file(sessions.s1, name, `<h1>${words}</h1>`));
  const { thread } = await machine.json<{ thread: string }>(sessions.s1, [
    "post",
    "--new",
    "--title",
    "Two pages",
    "--summary",
    "Words above them.",
    ...paths,
  ]);
  return thread;
}

const words = (page: Page, name: string) => page.frameLocator(`.cz-page iframe[title="${name}"]`).getByRole("heading");

test("a page whose link gets no answer says so, and comes by itself once the server answers", async ({ app, page }) => {
  const thread = await post(app, { "silent.html": "Here after all" });
  await page.clock.install();
  let asked = 0;
  // As after a router dropped the connection: neither an answer nor an error.
  await page.route(LINKS, (route) => (++asked === 1 ? undefined : route.continue()));
  await page.goto(`/t/${thread}`);
  await expect.poll(() => asked).toBe(1);
  await expect(page.getByText("Loading page…")).toBeVisible();
  await page.clock.fastForward(31_000);
  await expect(page.getByText(SAID)).toBeVisible();
  await expect(page.getByRole("button", { name: "Try again: silent.html" })).toBeVisible();
  // 5 seconds, and up to 8 more by chance.
  await page.clock.fastForward(13_100);
  await expect(words(page, "silent.html")).toHaveText("Here after all");
  await expect(page.getByText(SAID)).toHaveCount(0);
  expect(asked).toBe(2);
});

test("a page the server refuses waits for Try again, which works with the keyboard, in the dark and with large text", async ({
  app,
  page,
}) => {
  const thread = await post(app, { "gone.html": "Back again", "there.html": "Always here" });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.setViewportSize({ width: 390, height: 800 });
  await page.clock.install();
  const refused: string[] = [];
  let first = "";
  let open = false;
  await page.route(LINKS, (route) => {
    const link = new URL(route.request().url());
    if (link.searchParams.get("name") !== "gone.html" || open) return route.continue();
    first ||= link.pathname;
    refused.push(link.pathname);
    return route.fulfill({ status: 404, json: { error: { kind: "not_found", message: "no such file", fix: "" } } });
  });
  await page.goto(`/t/${thread}`);
  const button = page.getByRole("button", { name: "Try again: gone.html" });
  await expect(button).toBeVisible();
  await page.clock.fastForward(60_000);
  await page.clock.fastForward(60_000);
  expect(refused).toEqual([first]);

  await page.evaluate(() => (document.documentElement.style.fontSize = "200%"));
  const lost = page.locator(".cz-lost");
  const wide = await lost.evaluate((el) => [el.scrollWidth, el.clientWidth]);
  expect(wide[0]).toBeLessThanOrEqual(wide[1]!);
  expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  expect(await axeProblems(page, ".cz-lost")).toEqual([]);

  open = true;
  await button.focus();
  await page.keyboard.press("Enter");
  await expect(words(page, "gone.html")).toHaveText("Back again");
  await expect(page.locator('.cz-page:has(iframe[title="gone.html"])')).toBeFocused();
  await expect(page.getByRole("group", { name: "gone.html" })).toBeFocused();
  await page.getByRole("button", { name: "Next attachment" }).click();
  await expect(words(page, "there.html")).toHaveText("Always here");
});
