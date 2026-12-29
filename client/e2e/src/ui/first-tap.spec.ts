// The first artifact opened from the library doesn't wait for what loads by itself. Counted by the order the files are
// asked for in, not timed, so it is the same on every machine.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test, type World } from "./world.ts";

// Every file goes over the network, and is seen here.
test.use({ serviceWorkers: "block", viewport: { width: 412, height: 915 } });

/** The first file of each part that loads by itself once the rows show, but the menus': their buttons are there already. */
const BEHIND = /\/(?:background|signedOut|AccountUsage|PasskeyBanner|AgentPublishNotice)-[\w-]+\.js$/;
const PAGE = /\/ArtifactPage-[\w-]+\.js$/;
const row = (page: Page) => page.locator(".lib-main .lrow a.row").first();

/** Opens the library with every script held for a moment, so that those asked for together are told from those that wait. */
async function open(page: Page, world: World, saveData: boolean): Promise<string[]> {
  await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  await page.addInitScript((save) => {
    localStorage.setItem("cadenza.signedIn", localStorage.getItem("cadenza.signedIn") ?? "before");
    Object.defineProperty(navigator, "connection", { value: Object.assign(new EventTarget(), { saveData: save, effectiveType: "4g" }) });
  }, saveData);
  const session = await page.context().newCDPSession(page);
  await session.send("Network.enable");
  await session.send("Network.emulateNetworkConditions", { offline: false, latency: 300, downloadThroughput: -1, uploadThroughput: -1 });
  const asked: string[] = [];
  page.on("request", (r) => {
    const { pathname } = new URL(r.url());
    if (pathname.startsWith("/assets/")) asked.push(pathname);
  });
  await page.goto(world.url);
  await expect(row(page)).toBeVisible();
  return asked;
}

const at = (asked: string[], file: RegExp) => asked.findIndex((url) => file.test(url));
const once = (asked: string[]) => expect(asked.length, "nothing is asked for twice").toBe(new Set(asked).size);

test("the artifact page's files are asked for before what loads by itself after the rows", async ({ page, world }) => {
  const asked = await open(page, world, false);
  await expect.poll(() => at(asked, BEHIND), { timeout: 20_000 }).toBeGreaterThan(-1);
  expect(at(asked, PAGE), asked.join("\n")).toBeGreaterThan(-1);
  expect(at(asked, PAGE), asked.join("\n")).toBeLessThan(at(asked, BEHIND));
  await expect.poll(() => at(asked, /\/background-/), { timeout: 20_000 }).toBeGreaterThan(-1);
  const before = asked.length;
  await row(page).click();
  await expect(page.locator(".post-body > *, .note-page .cm-content, .file-view").first()).toBeVisible();
  expect(asked.slice(before).filter((url) => PAGE.test(url))).toEqual([]);
  once(asked);
});

test("who saves data gets the artifact page only when they open one, and then before what still waits", async ({ page, world }) => {
  const asked = await open(page, world, true);
  await expect.poll(() => at(asked, BEHIND), { timeout: 20_000 }).toBeGreaterThan(-1);
  expect(at(asked, PAGE), "not before anybody opens one").toBe(-1);
  await row(page).click();
  await expect.poll(() => at(asked, PAGE), { timeout: 20_000 }).toBeGreaterThan(-1);
  await expect.poll(() => at(asked, /\/background-/), { timeout: 20_000 }).toBeGreaterThan(-1);
  expect(at(asked, PAGE), asked.join("\n")).toBeLessThan(at(asked, /\/background-/));
  once(asked);
});

test("Filter is ready while the artifact page's files are still on their way", async ({ page, world }) => {
  let arrive = () => {};
  const held = new Promise<void>((done) => (arrive = done));
  await page.route(PAGE, async (route) => {
    await held;
    await route.continue();
  });
  const asked = await open(page, world, false);
  await expect.poll(() => at(asked, PAGE), { timeout: 20_000 }).toBeGreaterThan(-1);
  await expect(page.getByRole("button", { name: "Filter", exact: true }).first()).toBeEnabled();
  arrive();
});
