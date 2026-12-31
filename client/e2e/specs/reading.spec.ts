import { expect, guideCase, test } from "../src/fixtures.ts";

test("menu item strings are literal prefixes, but patterns can match a hint", async ({ app, page }) => {
  // Make the clicked item observable even where a pointer click does not give a button focus.
  await page.setContent(`<div role="menu" onclick="event.target.focus()">
    <button role="menuitem">Export .zip file</button>
    <button role="menuitem">Export gzip file</button>
    <button role="menuitem">Help: export .zip file</button>
  </div>`);
  await app.menuItem("Export .zip");
  await expect(app.menu.getByText("Export .zip file", { exact: true })).toBeFocused();
  await app.menuItem(/export \.zip/);
  await expect(app.menu.getByText(/^Help:/)).toBeFocused();
});

// Test guide group "Reading on the web".

guideCase("web-sidebar", "Sidebar on by default", ["library", "artifact"], async ({ app }) => {
  await app.gotoLibrary();
  await app.row(/Checkout redesign/).click();
  await expect(app.sidebar).toBeVisible();
  await expect(app.row(/Checkout redesign/, app.sidebar)).toHaveAttribute("aria-current", "page");
  await expect(app.crumbs).toContainText("vm0");
  await expect(app.crumbs).toContainText("shop-web");
  await expect(app.crumbs).toContainText("Checkout redesign");
});

guideCase("web-crumb", "Path filters the session", ["library", "artifact"], async ({ app }) => {
  await app.open("a1");
  await app.crumbs.getByRole("button", { name: "shop-web" }).click();
  await expect(app.row(/Checkout tests/, app.sidebar)).toBeVisible();
  await expect(app.row(/Pick a job queue/, app.sidebar)).toBeHidden();
});

guideCase("web-collapse", "One sidebar: hide and show", ["library", "artifact"], async ({ app, page }) => {
  await app.open("a3");
  await page.keyboard.press("Shift+L");
  await expect(app.sidebar).toBeHidden();
  await expect(app.crumbs).toContainText("Library");
  await app.button("Show sidebar").click();
  await expect(app.sidebar).toBeVisible();
  await page.keyboard.press("Shift+L");
  await page.keyboard.press("Control+K");
  await expect(app.sidebar).toBeVisible();
  await expect(app.search).toBeFocused();
  await page.keyboard.press("Escape");
  await page.mouse.move(0, 400);
  await expect(page.getByRole("dialog")).toBeHidden();
});

guideCase("web-library", "Library page and history", ["library", "artifact"], async ({ app, page }) => {
  await app.open("a3");
  await app.sidebar.getByRole("link", { name: /^Library/ }).click();
  await expect(app.heading(/^Library/)).toBeVisible();
  await page.goBack();
  await expect(app.crumbs).toContainText("Pick a job queue");
  await page.goForward();
  await expect(app.heading(/^Library/)).toBeVisible();
  await app.open("a3");
  await page.reload();
  await expect(app.crumbs).toContainText("Pick a job queue");
  await page.goto("/t/zzz");
  await expect(page.getByText("No longer available")).toBeVisible();
  await expect(app.search).toBeVisible();
});

guideCase("web-menu", "⋯ is a dropdown", ["artifact"], async ({ app, page }) => {
  await app.open("a1");
  await app.more.click();
  await expect(app.menu).toBeVisible();
  await page.keyboard.press("ArrowDown");
  await expect(app.menu.getByRole("menuitem").nth(1)).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(app.menu).toBeHidden();
  await expect(app.more).toBeFocused();
});

guideCase("web-menus-dialogs", "Menus drop down, dialogs sit centred", ["library", "artifact"], async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 640 });
  await app.open("a1");
  await app.more.click();
  const button = await app.more.boundingBox();
  const menu = await app.menu.boundingBox();
  expect(menu!.y).toBeGreaterThanOrEqual(button!.y + button!.height - 1);
  expect(menu!.y + menu!.height).toBeLessThanOrEqual(640);
  await app.menuItem("Agent access");
  const dialog = await app.dialog().boundingBox();
  expect(Math.abs(dialog!.x + dialog!.width / 2 - 640)).toBeLessThan(4);
  expect(dialog!.y + dialog!.height).toBeLessThanOrEqual(640);
});

guideCase("web-theme", "Theme picker", ["library", "look"], async ({ app, page }) => {
  await app.gotoLibrary();
  await app.moreMenu("Theme");
  const before = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  await app.menu.getByRole("radio", { name: "Dark" }).click();
  await expect.poll(() => page.evaluate(() => getComputedStyle(document.body).backgroundColor)).not.toBe(before);
  await expect(app.menu.getByRole("menuitemradio", { name: "Dracula" })).toBeVisible();
  await app.menu.getByRole("radio", { name: "Light" }).click();
  await expect(app.menu.getByRole("menuitemradio", { name: "Alucard" })).toBeVisible();
  await app.menu.getByRole("menuitem", { name: "Back" }).click();
  await expect(app.menu.getByRole("menuitem", { name: "Theme" })).toBeVisible();
  await page.keyboard.press("Escape");
  await app.open("a1");
  await app.more.click();
  await expect(app.menu.getByRole("menuitem", { name: "Theme" })).toBeHidden();
});

guideCase("web-upload", "Drop and paste files", ["library", "canvas"], async ({ app, page }) => {
  await app.gotoLibrary();
  const drop = async (name: string, body: string) => {
    const dt = await page.evaluateHandle(
      ([n, b]) => {
        const d = new DataTransfer();
        d.items.add(new File([b!], n!, { type: "text/plain" }));
        return d;
      },
      [name, body],
    );
    await page.dispatchEvent("body", "dragenter", { dataTransfer: dt });
    await page.dispatchEvent("body", "drop", { dataTransfer: dt });
  };
  // Nothing is sent until Done, which uploads the file and adds it to Yours.
  await drop("notes.txt", "hello");
  const sheet = app.dialog("Upload 1 file");
  await sheet.getByRole("button", { name: "Done" }).click();
  await expect(app.row(/notes\.txt/)).toBeVisible();
  await drop(".env", "API_KEY=abc");
  const refused = app.dialog(/Can't upload/);
  await expect(refused).toContainText("Looks like a secret (.env). Not uploaded.");
  await refused.getByRole("button", { name: "Close" }).last().click();
  await expect(app.row(/^\.env/)).toBeHidden();
});

guideCase("web-late", "Link to an artifact that isn't there yet", ["artifact"], async ({ app, page }) => {
  await app.open("a1");
  await page.goto("/t/zzz-not-yet");
  await expect(page.getByText("No longer available")).toBeVisible();
  // The real app cannot know an id before the server makes it: open the link
  // the moment the agent posts, before the library has synced it.
  const id = await app.arrive("web-late", { session: "extra", title: "Late artifact", template: "release-notes" });
  await app.open("web-late");
  await expect(app.crumbs).toContainText("Late artifact", { timeout: 15_000 });
  expect(page.url()).toContain(id);
});
