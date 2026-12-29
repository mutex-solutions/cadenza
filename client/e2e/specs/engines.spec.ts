// What depends on the browser's engine: where the keys go after a click, what a busy one shows, when a page zooms. It
// runs in Chromium, Firefox and WebKit (Safari's engine).
import { canvasText, canvasTexts, expectSaved, makeCanvas, newVersion, writeCanvas } from "../src/canvas.ts";
import { emptyTest, expect, test } from "../src/fixtures.ts";

for (const [name, typed, want] of [
  ["Checklist", "bread", "Milk.\n- [ ] bread\n- [ ] eggs\n"],
  ["Table", "bread", "Milk.\n\n| bread |  |\n| --- | --- |\n|  |  |\n"],
] as const) {
  emptyTest(`what is typed after ${name} goes into it`, async ({ page, cadenza }) => {
    await page.goto("/new");
    await writeCanvas(page, "Shopping\nMilk.");
    await page.getByRole("toolbar", { name: "Insert" }).getByRole("button", { name, exact: true }).click();
    await expect(canvasText(page)).toBeFocused();
    await page.keyboard.type(typed);
    if (name === "Checklist") {
      await page.keyboard.press("Enter");
      await page.keyboard.type("eggs");
    }
    await expect.poll(() => canvasTexts(cadenza.owner.client)).toEqual([want]);
    await expectSaved(page);
  });
}

emptyTest.describe("without the service worker, whose requests a test can't hold back in WebKit", () => {
  emptyTest.use({ serviceWorkers: "block" });

  emptyTest("a page whose live stream gets no answer still shows what changes", async ({ page, cadenza }) => {
    const { client } = cadenza.owner;
    const id = await makeCanvas(client, "Checkout words", "Say **Total**.");
    await page.clock.install();
    let asked = () => {};
    const silent = new Promise<void>((done) => (asked = done));
    // As after a router or a VPN dropped the connection: neither an answer nor an error.
    await page.route("**/api/v1/events/stream**", () => asked());
    await page.goto(`/a/${id}`);
    await expect(page.getByText("Say Total.")).toBeVisible();
    await silent;
    await newVersion(client, id);
    await page.clock.fastForward(11_000);
    await expect(page.getByText("never Grand total")).toBeVisible();
  });
});

emptyTest.describe("a file dropped as the library opens", () => {
  // Requests must reach page.route.
  emptyTest.use({ serviceWorkers: "block" });

  emptyTest("waits for the app and for the upload window, and is uploaded", async ({ page }) => {
    let signIn = () => {};
    let sendSheet = () => {};
    const signedIn = new Promise<void>((done) => (signIn = done));
    const sheet = new Promise<void>((done) => (sendSheet = done));
    await page.route("**/api/v1/me", (r) => signedIn.then(() => r.continue()));
    await page.route("**/assets/UploadDialog-*.js", (r) => sheet.then(() => r.continue()));
    await page.goto("/");
    await expect(page.getByText("Loading…")).toBeVisible();
    const taken = await page.evaluate(() => {
      const dataTransfer = new DataTransfer();
      dataTransfer.items.add(new File(["hello"], "notes.txt", { type: "text/plain" }));
      // Not taken, the browser would leave the page for the file.
      return ["dragover", "drop"].map(
        (kind) => !document.body.dispatchEvent(new DragEvent(kind, { dataTransfer, bubbles: true, cancelable: true })),
      );
    });
    expect(taken).toEqual([true, true]);
    signIn();
    await expect(page.getByText("Getting ready to upload 1 file…")).toBeVisible();
    sendSheet();
    const dialog = page.getByRole("dialog", { name: "Upload 1 file" });
    await expect(dialog).toContainText("notes.txt");
    await expect(page.getByText("Getting ready to upload 1 file…")).toBeHidden();
    // A new account's welcome comes over it.
    await page.getByRole("button", { name: "Not now", exact: true }).click();
    await dialog.getByRole("button", { name: "Done" }).click();
    await expect(page.getByRole("heading", { name: "notes.txt" }).first()).toBeVisible();
  });
});

emptyTest("the first key in a new drawing picks its tool", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: "New drawing" }).click();
  await page.locator(".draw-board canvas.interactive").waitFor();
  await expect(page.locator(".draw-board .excalidraw-container")).toBeFocused();
  await page.keyboard.press("r");
  const board = (await page.locator(".draw-board").boundingBox())!;
  await page.mouse.move(board.x + board.width / 2, board.y + board.height / 2);
  await page.mouse.down();
  await page.mouse.move(board.x + board.width / 2 + 120, board.y + board.height / 2 + 80, { steps: 4 });
  await page.mouse.up();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toHaveAttribute("aria-disabled", "false");
});

test("Escape gives the keyboard back to the menu that opened Share, whose letter works in it", async ({ app, page }) => {
  await app.open("a1");
  await app.more.focus();
  await page.keyboard.press("Enter");
  await expect(app.menu.getByRole("menuitem", { name: /^Share/ })).toBeVisible();
  await page.keyboard.press("Shift+S");
  // The dialog that says "Loading…" has made way for this one.
  await expect(app.share.getByRole("radio", { name: "Send a copy" }).or(app.share.getByText("Send a copy")).first()).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(app.dialog()).toHaveCount(0);
  await expect(app.more).toBeFocused();
});

test("Escape gives the keyboard back to the line under the title that opened Agent access", async ({ app, page }) => {
  await app.open("u1");
  const line = page.locator(".cz-access-lines").getByRole("button").first();
  await line.focus();
  await page.keyboard.press("Enter");
  await expect(app.dialog("Agent access")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(app.dialog()).toHaveCount(0);
  await expect(line).toBeFocused();
});

test("a library row can be read from its first moment, also when the browser is too busy to move it", async ({ app }) => {
  await app.gotoLibrary();
  const row = app.row(/Checkout redesign/);
  await expect(row).toBeVisible();
  const first = await row.evaluate((el) => {
    const moves = (el.closest(".lrow") ?? el).getAnimations();
    for (const move of moves) {
      move.pause();
      move.currentTime = 0;
    }
    return { moves: moves.length, opacity: getComputedStyle(el.closest(".lrow") ?? el).opacity };
  });
  expect(first).toEqual({ moves: 1, opacity: "1" });
});

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("fields have letters of 16px or more, so an iPhone does not zoom the page to them", async ({ app, page, browserName }) => {
    test.skip(browserName === "firefox", "Playwright's Firefox has no phone's pointer");
    const small = () =>
      page
        .locator("input:visible, textarea:visible, select:visible")
        .evaluateAll((all) =>
          all
            .filter((el) => !el.matches("[type=checkbox], [type=radio]") && parseFloat(getComputedStyle(el).fontSize) < 16)
            .map(
              (el) => `${el.getAttribute("aria-label") ?? el.getAttribute("placeholder") ?? el.className} ${getComputedStyle(el).fontSize}`,
            ),
        );
    await app.gotoLibrary();
    await expect(app.search).toBeVisible();
    expect.soft(await small()).toEqual([]);
    await app.open("a1");
    await expect(page.locator("textarea").first()).toBeVisible();
    expect.soft(await small()).toEqual([]);
    await page.goto("/");
    await page.getByRole("button", { name: "Add a note or files" }).first().click();
    await page.getByRole("menuitem", { name: "New drawing" }).click();
    await expect(page.getByRole("textbox", { name: "Title" })).toBeVisible();
    expect.soft(await small()).toEqual([]);
  });
});
