// A key pressed before the page can take it does what it does a moment later. It runs in Chromium, Firefox and WebKit.
import type { Page } from "@playwright/test";
import { expect, peopleTest, test } from "../src/fixtures.ts";

/** Holds these requests back until `go`; `asked` ends with the first one. */
async function hold(page: Page, what: RegExp): Promise<{ asked: Promise<void>; go: () => void }> {
  let ask = () => {};
  let go = () => {};
  const asked = new Promise<void>((done) => (ask = done));
  const held = new Promise<void>((done) => (go = done));
  await page.route(what, async (route) => {
    ask();
    await held;
    await route.continue();
  });
  return { asked, go };
}

const ME = /\/api\/v1\/me$/;
const KEY_LIST = /\/assets\/lateKeys-[^/]*\.js$/;
/** Whose an artifact is: its own answer says so, and its row in the library. */
const WHOSE = /\/api\/v1\/(artifacts\/[^/]+\/sharing|library(\?.*)?)$/;

for (const [who, it] of [
  ["one account", test],
  ["several accounts", peopleTest],
] as const) {
  it.describe(`on a server with ${who}`, () => {
    // A test can't hold back the requests of a service worker in WebKit.
    it.use({ serviceWorkers: "block" });

    for (const [when, what] of [
      ["the app says Loading…", ME],
      ["the key list loads", KEY_LIST],
    ] as const) {
      it(`ctrl K pressed while ${when} goes to the search`, async ({ app, page }) => {
        const held = await hold(page, what);
        await app.gotoLibrary();
        await (what === ME ? expect(page.getByText("Loading…")).toBeVisible() : held.asked);
        await page.keyboard.press("Control+K");
        held.go();
        await expect(app.search).toBeFocused();
      });
    }
  });
}

test.describe("an artifact while it loads", () => {
  test.use({ serviceWorkers: "block" });

  test("only a key pressed after loading answers the card", async ({ app, page }) => {
    const id = await app.arrive("early-review", { session: "extra", title: "Early review", template: "note", review: true });
    const answers: string[] = [];
    await page.route("**/questions/*/answer", async (route) => {
      answers.push(route.request().method());
      await route.fulfill({ status: 204 });
    });
    const me = await hold(page, ME);
    const keys = await hold(page, KEY_LIST);
    await page.goto(`/a/${id}`);
    await expect(page.getByText("Loading…")).toBeVisible();
    await page.keyboard.press("a");
    me.go();
    await expect(app.card(/wants your OK/).getByRole("button", { name: /^Approve/ })).toBeVisible();
    await keys.asked;
    // Help runs after the earlier key, so its dialog marks the end of replay.
    await page.keyboard.press("?");
    keys.go();
    await expect(app.dialog("Keys")).toBeVisible();
    expect(answers).toEqual([]);
    await page.keyboard.press("Escape");
    await expect(app.dialog()).toHaveCount(0);
    await page.keyboard.press("a");
    await expect.poll(() => answers).toEqual(["POST"]);
  });

  test("c pressed as soon as its text shows opens Comment, once", async ({ app, page }) => {
    const whose = await hold(page, WHOSE);
    await app.open("a7");
    await whose.asked;
    await page.keyboard.press("c");
    await expect(app.dialog()).toHaveCount(0);
    whose.go();
    await expect(app.dialog("Comment")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(app.dialog()).toHaveCount(0);
  });
});
