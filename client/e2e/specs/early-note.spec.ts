// What somebody types right after Edit or New note is there once the editor stands, however late its files come: each
// letter once and in its place. It runs in Chromium, Firefox and WebKit.
import type { Page } from "@playwright/test";
import { canvasText, expectSaved, makeCanvas } from "../src/canvas.ts";
import { allowClipboard, copiedText, pasteItem } from "../src/clipboard.ts";
import { emptyTest as test, expect, test as seededTest } from "../src/fixtures.ts";

const EDITOR = /\/assets\/cm-view-[^/]*\.js(\?.*)?$/;
const PICTURE = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";

// A test can't hold back the requests of a service worker in WebKit.
test.use({ serviceWorkers: "block" });

/** Holds the editor's file back until the function it returns is called. */
async function holdEditor(page: Page): Promise<() => void> {
  let go = () => {};
  const held = new Promise<void>((done) => (go = done));
  await page.route(EDITOR, async (route) => {
    await held;
    await route.continue();
  });
  return go;
}

/** Opens a note to read. */
async function read(page: Page, id: string): Promise<void> {
  await page.goto(`/a/${id}`);
  await expect(page.getByRole("button", { name: "Edit", exact: true })).toBeVisible();
  await expect(page.locator("#main h1").first()).toBeFocused();
}

/** The field that takes what is typed until the editor stands. */
const early = (page: Page) => page.getByRole("textbox", { name: "Note", exact: true });
const leavingQuestion = (page: Page) => page.getByRole("dialog", { name: "Your changes aren't saved" });

/** The editor's text, line by line, without what it draws around it. */
const lines = (page: Page) => page.locator(".cm-content .cm-line").allTextContents();

for (const by of ["Edit", "e"]) {
  test(`what is typed right after ${by} goes into the note, whole and in order`, async ({ cadenza, page }) => {
    const { client } = cadenza.owner;
    const id = await makeCanvas(client, "Cabin", "Bring wood.");
    const go = await holdEditor(page);
    await read(page, id);
    if (by === "e") await page.keyboard.press("e");
    else await page.getByRole("button", { name: "Edit", exact: true }).click();
    await page.keyboard.type("cabin words are here. ");
    // A screen reader is in a text from the first moment, and nobody takes it for the editor.
    await expect(early(page)).toBeFocused();
    await expect(canvasText(page)).toHaveCount(0);
    go();
    await expect(page.locator(".cm-content")).toBeFocused();
    await page.keyboard.type("More. ");
    await expect.poll(() => lines(page)).toEqual(["Cabin", "cabin words are here. More. Bring wood."]);
    await expectSaved(page);
    await expect(canvasText(page)).toHaveCount(1);
    const { draft } = await client.call("thread-view", { params: { id } });
    const saved = await client.call("draft", { params: { id: draft?.id ?? "" } });
    expect([saved.title, saved.body]).toEqual(["Cabin", "cabin words are here. More. Bring wood."]);
  });
}

test("the first line typed right after New note is its title", async ({ cadenza, page }) => {
  void cadenza;
  const go = await holdEditor(page);
  await page.goto("/");
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: /New note/ }).click();
  await page.keyboard.type("Packing list");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Tent");
  go();
  await expect.poll(() => lines(page)).toEqual(["Packing list", "Tent", ""]);
  await expect(page.locator("#main h1")).toHaveText("Packing list");
  await expectSaved(page);
});

test("keys that aren't letters do what they do in the editor", async ({ cadenza, page }) => {
  const go = await holdEditor(page);
  await read(page, await makeCanvas(cadenza.owner.client, "Keys", "end"));
  await page.keyboard.press("e");
  await page.keyboard.type("onex");
  await page.keyboard.press("Backspace");
  await page.keyboard.press("Enter");
  await page.keyboard.type("to");
  await page.keyboard.press("ArrowLeft");
  await page.keyboard.type("w");
  await page.keyboard.press("Escape");
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("Home");
  await page.keyboard.type("- ");
  // The list goes on, as in the editor.
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await page.keyboard.type("and");
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.type("!");
  go();
  await expect.poll(() => canvasText(page).evaluate((el) => el.textContent)).toContain("!");
  await page.keyboard.press("ControlOrMeta+Home"); // Away from the lines, so that the list's marks are drawn.
  await expect
    .poll(async () => (await lines(page)).slice(1).map((l) => l.replace(/^(-|•)\s*/, "- ")))
    .toEqual(["- one", "- and", "twoend!"]);
});

test("a key held down writes its letter as often as it says, and the one that opened the note writes nothing", async ({
  cadenza,
  page,
}) => {
  const go = await holdEditor(page);
  await read(page, await makeCanvas(cadenza.owner.client, "Held", "end"));
  for (let i = 0; i < 4; i++) await page.keyboard.down("e");
  await page.keyboard.up("e");
  for (let i = 0; i < 3; i++) await page.keyboard.down("x");
  await page.keyboard.up("x");
  go();
  await expect.poll(() => lines(page)).toEqual(["Held", "xxxend"]);
});

test("text and a picture pasted right after Edit go in where they were pasted", async ({ cadenza, page }) => {
  const go = await holdEditor(page);
  await read(page, await makeCanvas(cadenza.owner.client, "Pasted", "end"));
  await page.keyboard.press("e");
  await page.keyboard.type("a ");
  await pasteItem(page, "text/html", Buffer.from("<p>from a page</p>").toString("base64"));
  await page.keyboard.type(" b ");
  await pasteItem(page, "image/png", PICTURE);
  go();
  await expect(canvasText(page).getByRole("img", { name: "Picture" })).toBeVisible();
  await expect.poll(async () => (await lines(page)).join("\n")).toContain("a from a page b ");
  await expectSaved(page);
});

test("a word a keyboard composes goes in once it is finished", async ({ cadenza, page, browserName }) => {
  test.skip(browserName !== "chromium", "only Chromium lets a test compose; typedAhead.test.ts has the events of the others");
  const go = await holdEditor(page);
  await read(page, await makeCanvas(cadenza.owner.client, "Telex", "end"));
  await page.keyboard.press("e");
  await page.keyboard.type("di ");
  const cdp = await page.context().newCDPSession(page);
  const compose = (text: string) => cdp.send("Input.imeSetComposition", { text, selectionStart: text.length, selectionEnd: text.length });
  await compose("tie");
  await compose("tiê");
  go();
  await expect(page.locator(".cm-content")).toBeVisible();
  await compose("tiế");
  await compose("tiến");
  await cdp.send("Input.insertText", { text: "tiến" });
  await expect(page.locator(".cm-content")).toBeFocused();
  await page.keyboard.type(" lên ");
  await expect.poll(() => lines(page)).toEqual(["Telex", "di tiến lên end"]);
});

test("Back before the editor stands leaves once what was typed is saved", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Left early", "end");
  const go = await holdEditor(page);
  await read(page, id);
  await page.keyboard.press("e");
  await page.keyboard.type("kept ");
  await page.goBack();
  go();
  await expect(page.locator(".cz-tempo")).toBeVisible();
  expect(new URL(page.url()).pathname).toBe(`/a/${id}`);
  await expect.poll(async () => (await client.call("thread-view", { params: { id } })).draft?.id).toBeTruthy();
  const { draft } = await client.call("thread-view", { params: { id } });
  expect((await client.call("draft", { params: { id: draft?.id ?? "" } })).body).toBe("kept end");
});

test("an editor that can't be loaded keeps what was typed, asks before leaving, and has it once it loads", async ({ cadenza, page }) => {
  const id = await makeCanvas(cadenza.owner.client, "No editor", "end");
  await page.route(EDITOR, (route) => route.abort());
  await read(page, id);
  await page.keyboard.press("e");
  await page.keyboard.type("still ");
  const again = page.getByRole("button", { name: "Try again" });
  await expect(again).toBeVisible();
  await page.keyboard.type("here ");
  await page.getByRole("button", { name: /Back/ }).click();
  const question = page.getByRole("dialog", { name: "Your changes aren't saved" });
  await expect(question).toBeVisible();
  await question.getByRole("button", { name: "Close" }).first().click();
  await page.unroute(EDITOR);
  await again.click();
  await expect.poll(() => lines(page)).toEqual(["No editor", "still here end"]);
});

test("Back waits for a late editor, saves what was typed, and asks nothing", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Late", "end");
  // The note's page is late as well: whoever asks before it is left comes with it.
  let page1 = () => {};
  const held = new Promise<void>((done) => (page1 = done));
  await page.route(/\/assets\/NotePage-[^/]*\.js(\?.*)?$/, async (route) => {
    await held;
    await route.continue();
  });
  const go = await holdEditor(page);
  await read(page, id);
  await page.keyboard.press("e");
  await page.keyboard.type("kept ");
  // A question that comes and goes counts as well: somebody may press Enter meanwhile.
  await page.evaluate(() => {
    const asked = () => document.querySelector("[role=dialog]") && (document.body.dataset.asked = "yes");
    new MutationObserver(asked).observe(document.body, { childList: true, subtree: true });
  });
  await page.goBack();
  setTimeout(page1, 300);
  setTimeout(go, 1_300);
  await expect(page.locator(".cz-tempo")).toBeVisible();
  expect(await page.evaluate(() => document.body.dataset.asked)).toBeUndefined();
  await expect.poll(async () => (await client.call("thread-view", { params: { id } })).draft?.id).toBeTruthy();
  const { draft } = await client.call("thread-view", { params: { id } });
  expect((await client.call("draft", { params: { id: draft?.id ?? "" } })).body).toBe("kept end");
});

for (const when of ["before", "once"]) {
  test(`Skip to content goes to the page's content ${when} the editor stands, and what was typed stays`, async ({
    cadenza,
    page,
    browserName,
  }) => {
    const go = await holdEditor(page);
    await read(page, await makeCanvas(cadenza.owner.client, "Skipped", "end"));
    await page.keyboard.press("e");
    await page.keyboard.type("one ");
    const skip = page.getByRole("link", { name: "Skip to content" });
    if (when === "once") {
      go();
      await expect(page.locator(".cm-content")).toBeFocused();
    }
    // Firefox goes from the field to the page and back to the field, so there the link gets the keyboard at once.
    if (when === "before" && browserName === "firefox") await skip.focus();
    else for (let i = 0; i < 2; i++) await page.keyboard.press("Tab");
    await expect(skip).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/#main$/);
    await expect(page.locator("body > textarea:focus")).toHaveCount(0);
    if (when === "once") await expect(early(page)).toHaveCount(0);
    go();
    await expect.poll(() => lines(page)).toEqual(["Skipped", "one end"]);
  });
}

test("a note that waits for a choice about an older draft takes no words, and the way out gives them", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Older", "end");
  await client.call("draft-save", { body: { artifact_id: id, title: "Older", body: "Older words.", files: [] } });
  await allowClipboard(page.context());
  const go = await holdEditor(page);
  await read(page, id);
  await page.keyboard.press("e");
  await page.keyboard.type("words here ");
  go();
  await page.getByRole("button", { name: "Show", exact: true }).click();
  await expect(canvasText(page)).not.toBeEditable();
  expect(await lines(page)).toEqual(["Older", "end"]);
  await page.getByRole("button", { name: /Back/ }).click();
  await leavingQuestion(page).getByRole("button", { name: "Copy text" }).click();
  await expect(leavingQuestion(page).getByText("Copied")).toBeVisible();
  expect(await copiedText(page)).toBe("words here ");
  await page.bringToFront();
  await leavingQuestion(page).getByRole("button", { name: "Close" }).first().click();
  await page.getByRole("button", { name: "Discard", exact: true }).click();
  await expect.poll(() => lines(page)).toEqual(["Older", "words here end"]);
});

test("a key pressed as a note isn't found leaves the page's keys working", async ({ cadenza, page }) => {
  void cadenza;
  await page.goto("/a/t_nothere/edit");
  await expect(page.getByRole("button", { name: "Try again" })).toBeVisible();
  await page.keyboard.press("x");
  await expect(early(page)).toHaveCount(0);
  await expect(async () => {
    await page.keyboard.press("?");
    await expect(page.getByRole("dialog")).toBeVisible({ timeout: 1_000 });
  }).toPass();
});

seededTest("what is typed right after a part's comment button goes into the comment", async ({ app, page }) => {
  await page.route(/\/assets\/BlockComments-[^/]*\.js(\?.*)?$/, async (route) => {
    await new Promise((later) => setTimeout(later, 700));
    await route.continue();
  });
  await app.open("a1");
  await page.locator(".cz-comment:visible").first().click();
  await page.keyboard.type("cabin words");
  await expect(page.getByRole("dialog").getByRole("textbox")).toHaveValue("cabin words");
});
