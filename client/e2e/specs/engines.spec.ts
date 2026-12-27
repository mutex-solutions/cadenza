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
