// Keys for agents in a real browser, with the real checks and sealing, against a server that answers as it likes.
import { formsIn, openSealed, valuesIn } from "@cadenza/key-card/test/helper";
import { gitHub, gitHubCode, KeyStub } from "@cadenza/key-card/test/stub";
import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import { keptIn, openKeys, serveKeys, type Trail } from "../src/keys.ts";

test.use({ serviceWorkers: "block" });

const KEY = "marker-key-9f3a-zq";
const USER = "marker-user-5b1c-zq";
const WORDS = ["split", "planet", "mind", "wheat", "list", "neither", "solution", "vast"];
const words = async (page: Page) => (await page.locator(".key-eight li").allTextContents()).map((word) => word.replace(/^\d/, ""));

async function searched(page: Page, trail: Trail) {
  const all = JSON.stringify([trail, await keptIn(page)]);
  return [KEY, USER].flatMap((value) => formsIn(all, value));
}

/** The person compares the words on this browser. */
async function compare(page: Page, machine: string) {
  await openKeys(page, machine);
  await page.getByRole("button", { name: "Compare" }).click();
  expect(await words(page)).toEqual(WORDS);
  await page.getByRole("button", { name: "They match" }).click();
  await expect(page.getByText("Its agents can ask you for keys.")).toBeVisible();
}

test("a key goes only to the computer whose words were compared, and stays nowhere", async ({ page, cadenza }) => {
  const stub = new KeyStub();
  const { machine } = stub.computer();
  const row = stub.ask({ duration: 3600, why: "Publish the package" });
  const trail = await serveKeys(page, cadenza, stub);
  await openKeys(page, row.id);
  await expect(page.getByText("Compare the eight words first.")).toBeVisible();
  await expect(page.locator("main")).not.toContainText("Publish the package");
  await compare(page, machine);

  await openKeys(page, row.id);
  await page.getByRole("radio", { name: /^15 min/ }).click();
  const field = page.getByRole("textbox", { name: "Key" });
  await field.click();
  await page.keyboard.type("abc");
  await expect(page.getByText("Too short.")).toBeVisible();
  const end = await page.locator(".key-what").innerText();
  expect(end).toMatch(/until .+\d/);
  const give = page.getByRole("button", { name: `Give ${/until .+/.exec(end)?.[0]}`, exact: true });
  await expect(give).toBeDisabled();
  await field.fill(KEY);
  await give.click();
  await expect(page.getByText("In use by Claude Code on “Studio”")).toBeVisible();
  await expect(page.locator("form.key-give")).toHaveCount(0);

  const { sealed, duration } = stub.sent.at(-1)!.body as { sealed: string; duration: number };
  expect([duration, valuesIn(await openSealed(sealed, row.request), row.request, duration)]).toEqual([900, [KEY]]);
  expect(await searched(page, trail)).toEqual([]);

  await page.getByRole("button", { name: "Stop", exact: true }).click();
  await expect(page.getByText("Stopped for Claude Code on “Studio”")).toBeVisible();
});

test("a sign-in is typed without any password field, and several lines are refused", async ({ page, cadenza }) => {
  const stub = new KeyStub();
  const { machine } = stub.computer();
  const row = stub.ask(gitHub);
  const trail = await serveKeys(page, cadenza, stub);
  await compare(page, machine);
  await openKeys(page, row.id);
  const user = page.getByRole("textbox", { name: /^Username/ });
  const password = page.getByRole("textbox", { name: "Password" });
  await expect(page.locator("input[type=password]")).toHaveCount(0);
  expect(
    await password.evaluate((e: HTMLInputElement) => [e.readOnly, getComputedStyle(e).getPropertyValue("-webkit-text-security")]),
  ).toEqual([true, "disc"]);
  await user.click();
  await page.keyboard.type(USER);
  await page.keyboard.press("Tab");
  await password.evaluate((e) => {
    // Firefox gives a synthetic paste its own clipboard instead of the one passed in.
    const paste = new ClipboardEvent("paste", { clipboardData: new DataTransfer(), bubbles: true, cancelable: true });
    paste.clipboardData!.setData("text/plain", "first\nsecond");
    e.dispatchEvent(paste);
  });
  await expect(page.getByText("One line only.")).toBeVisible();
  expect(await password.inputValue()).toBe("");
  await password.fill(KEY);
  const sent = stub.sent.length;
  await user.focus();
  await page.keyboard.press("Enter");
  await expect(password).toBeFocused();
  // Enter goes on to the button and gives nothing: the person presses it.
  await page.keyboard.press("Enter");
  const give = page.getByRole("button", { name: "Fill in and submit" });
  await expect(give).toBeFocused();
  expect(stub.sent.length).toBe(sent);
  await give.click();
  await expect(page.getByText("Given to Claude Code on “Studio”")).toBeVisible();
  const { sealed } = stub.sent.at(-1)!.body as { sealed: string };
  expect(valuesIn(await openSealed(sealed, row.request), row.request, 0)).toEqual([USER, KEY]);
  expect(await searched(page, trail)).toEqual([]);
});

// Firefox reads the default letter size when the browser starts, not per page.
const largeLetters = test.extend({
  launchOptions: async ({ launchOptions, browserName }, use) => {
    if (browserName !== "firefox") return use(launchOptions);
    await use({ ...launchOptions, firefoxUserPrefs: { ...launchOptions.firefoxUserPrefs, "font.size.variable.x-western": 32 } });
  },
});

for (const [width, height, letters] of [
  [375, 667, 16],
  [481, 667, 16],
  [390, 844, 16],
  [375, 667, 32],
  [390, 844, 32],
] as const) {
  const it = letters === 32 ? largeLetters : test;
  const title = `on ${width} by ${height} with letters of ${letters}px who, where and what show without scrolling`;
  it(title, async ({ page, cadenza, browserName }) => {
    test.skip(browserName === "webkit" && letters === 32, "Playwright WebKit has no default font size preference or CDP session.");
    await page.setViewportSize({ width, height });
    if (browserName === "chromium")
      await (await page.context().newCDPSession(page)).send("Page.setFontSizes", { fontSizes: { standard: letters } });
    expect(await page.evaluate(() => getComputedStyle(document.documentElement).fontSize)).toBe(`${letters}px`);
    const stub = new KeyStub();
    const { machine } = stub.computer();
    await serveKeys(page, cadenza, stub);
    await compare(page, machine);
    const seen = async (what: string) => {
      const box = (await page.locator(what).first().boundingBox())!;
      expect(box.y, what).toBeGreaterThanOrEqual(0);
      expect(box.y + box.height, what).toBeLessThanOrEqual(height);
    };
    for (const [ask, what] of [
      [gitHub, ".key-head > p:last-child"],
      [gitHubCode, ".key-head > p:last-child"],
      [{ ...gitHub, duration: 900 }, ".key-head > p:last-child"],
      [{}, ".key-cmd"],
      [{ duration: 900 }, ".key-cmd"],
    ] as const) {
      await openKeys(page, stub.ask(ask).id);
      const field = page.locator(".key-card input:not([type=radio])").first();
      await expect(field).toBeVisible();
      if ("submit" in ask) await expect(page.locator(what)).toHaveText("Cadenza also submits the form.");
      for (const part of [".key-head > p:first-child", ".key-head h2", what]) await seen(part);
      // With large text, or with the choice of a time, there is no room for it.
      if (letters === 16 && !("duration" in ask)) await seen(".key-card input");
    }
  });
}

test("a word longer than its line goes on beside the arrow that says so, not under it", async ({ page, cadenza }) => {
  const stub = new KeyStub();
  const { machine } = stub.computer();
  await serveKeys(page, cadenza, stub);
  await compare(page, machine);
  await page.setViewportSize({ width: 390, height: 844 });
  await openKeys(page, stub.ask({ argv: ["gh"], vars: ["HTTPS_PROXY=http://a-long-name.of-a-proxy.shop.example:3128"] }).id);
  const lines = await page
    .locator(".key-added .key-cmd i")
    .first()
    .evaluate((word) => {
      const text = document.createRange();
      text.selectNodeContents(word);
      return Array.from(text.getClientRects(), (line) => line.left);
    });
  expect(lines.length).toBeGreaterThan(1);
  expect(lines[1]! - lines[0]!).toBeGreaterThan(10);
});

test("a server that puts its own lock on a request gets nothing", async ({ page, cadenza }) => {
  const stub = new KeyStub();
  const { machine } = stub.computer();
  const trail = await serveKeys(page, cadenza, stub);
  await compare(page, machine);
  const before = stub.sent.length;
  for (const how of ["same signature", "own signature"] as const) {
    // Before the page was opened.
    const early = stub.ask({ why: "Hurry" });
    stub.swapLock(early, how);
    await openKeys(page, early.id);
    await expect(page.getByRole("heading", { name: "“Studio”" })).toBeVisible();
    await expect(page.locator("main input")).toHaveCount(0);
    await expect(page.locator("main")).not.toContainText("Hurry");
    // While the person types.
    const late = stub.ask();
    await openKeys(page, late.id);
    await page.getByRole("textbox", { name: "Key" }).click();
    await page.keyboard.type(KEY);
    stub.swapLock(late, how);
    await page.getByRole("button", { name: "Give once" }).click();
    await expect(page.getByRole("heading", { name: "“Studio”" })).toBeVisible();
    await expect(page.locator("main input")).toHaveCount(0);
  }
  expect([stub.sent.length, await searched(page, trail)]).toEqual([before, []]);
});

test("a script that the browser itself adds to every page doesn't keep keys for agents from opening", async ({ page, cadenza }) => {
  const stub = new KeyStub();
  stub.computer();
  const row = stub.ask();
  await serveKeys(page, cadenza, stub);
  // As an extension or a virus scanner does, with an address of its own each time.
  await page.addInitScript(() => {
    const add = () =>
      document.head.append(Object.assign(document.createElement("script"), { src: `https://scan.example/${Math.random()}/main.js` }));
    if (document.head) add();
    else document.addEventListener("DOMContentLoaded", add);
  });
  let loads = 0;
  page.on("load", () => loads++);
  await openKeys(page, row.id);
  await expect(page.getByText("Compare the eight words first.")).toBeVisible();
  // Once more at most, for the script could have come with signing in.
  expect(loads).toBeLessThanOrEqual(2);
});

test("a server that stands in for the computer shows other words", async ({ page, cadenza }) => {
  const stub = new KeyStub();
  const computer = stub.computer({ state: "new" });
  stub.swapComputer(computer);
  await serveKeys(page, cadenza, stub);
  await openKeys(page, computer.machine);
  await expect(page.locator(".key-eight li")).toHaveCount(8);
  expect(await words(page)).not.toEqual(WORDS);
  await page.getByRole("button", { name: "They don’t match" }).click();
  await expect(page.getByText("The words didn’t match.")).toBeVisible();
});

test("nothing of it loads, shows or is asked where the server has it switched off", async ({ page, cadenza }) => {
  const stub = new KeyStub();
  stub.computer();
  stub.ask(
    { duration: 3600 },
    { state: "live", mine: true, given: Date.now() / 1000 - 9, duration: 3600, until: Date.now() / 1000 + 3591 },
  );
  const trail = await serveKeys(page, cadenza, stub, ["share"]);
  await page.goto("https://cadenza.example/");
  await expect(page.getByRole("searchbox").or(page.getByRole("combobox")).first()).toBeVisible();
  await openKeys(page);
  await expect(page.getByText("/settings/agent-keys")).toBeVisible();
  await expect(page.getByRole("link", { name: /Keys for agents/ })).toHaveCount(0);
  expect(trail.filter((line) => /\/key-|KeySettings|KeysInUse|pinStore/.test(line))).toEqual([]);
});
