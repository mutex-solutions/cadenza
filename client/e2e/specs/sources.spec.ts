import { readFile } from "node:fs/promises";
import { expect, guideCase } from "../src/fixtures.ts";

// Test guide group "Sources and copies". Cases with a second source need a
// second server in the scenario (Mutex); the one-source and filter cases run
// on Home alone.

guideCase("src-bands", "Source bands", ["library", "sources"], async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.heading("Home")).toBeVisible();
  await expect(app.heading("Mutex")).toBeVisible();
  await app.button(/^Mutex/).click();
  await page.reload();
  await expect(app.row(/Nightly build is red/)).toBeHidden();
  await app.button(/^Mutex/).click();
});

guideCase("src-one", "One source, nothing changes", ["library", "artifact"], async ({ app }) => {
  await app.gotoLibrary();
  await expect(app.heading("Home")).toBeHidden();
  await app.open("a1");
  await expect(app.crumbs).not.toContainText("Home");
  await app.moreMenu("Who can read this");
  // No "Agents on Home" subtitle; "Agents on one CLI" is a choice, not a source.
  await expect(app.dialog("Who can read this")).not.toContainText(/Agents on (?!one CLI)/);
});

guideCase("src-filter", "One filter line", ["library"], async ({ app, page }) => {
  for (const width of [1280, 884, 360]) {
    await page.setViewportSize({ width, height: 900 });
    await app.gotoLibrary();
    await page.keyboard.press("f");
    await app.pickFilter("Yours");
    await app.pickFilter("vm0");
    await page.keyboard.press("Escape");
    await expect(app.filter).toHaveAccessibleName(/Filter, 2 set/);
    await expect(app.resultLine.getByRole("button", { name: "Remove vm0" })).toBeVisible();
    const line = (await app.filter.locator("..").boundingBox())!;
    expect(line.height).toBeLessThan(60);
    await app.resultLine.getByRole("button", { name: "Remove vm0" }).click();
    await expect(app.resultLine).not.toContainText("vm0");
    await app.resultLine.getByRole("button", { name: "Clear" }).click();
  }
});

guideCase("src-filter-phone", "Filter on the phone", ["library", "phone", "people"], async ({ app, page }) => {
  await page.setViewportSize({ width: 412, height: 915 });
  await app.gotoLibrary();
  await app.filter.click();
  const sheet = app.dialog(/Filter/);
  await expect(sheet.getByRole("radio", { name: "Mai Tran" })).toBeHidden();
  await sheet.getByRole("radio", { name: "Shared with you" }).check();
  await sheet.getByRole("radio", { name: "Mai Tran" }).check();
});

guideCase("src-empty", "Empty results say why", ["library"], async ({ app, page }) => {
  await app.gotoLibrary();
  await app.pickFilter("Yours");
  await app.pickFilter("macbook");
  await page.keyboard.press("Escape");
  await expect(app.library).toContainText("Nothing of yours on macbook");
  await expect(app.resultLine.getByRole("button", { name: "Clear" })).toBeVisible();
  await app.resultLine.getByRole("button", { name: "Clear" }).click();
});

guideCase("src-path", "Source in the path", ["library", "artifact", "sources"], async ({ app, page }) => {
  await app.open("nb1");
  await page.keyboard.press("Shift+L");
  await expect(app.crumbs).toHaveText(/Library › Mutex › build-1 › infra › Nightly build is red/);
  await app.crumbs.getByRole("link", { name: "Mutex" }).click();
  await expect(app.resultLine).toContainText("Mutex");
});

guideCase("src-copy", "Save a copy across sources", ["artifact", "sources", "people"], async ({ app }) => {
  await app.open("x1a");
  await app.moreMenu("Save a copy");
  await app.dialog("Save a copy").getByRole("button", { name: "Save" }).click();
  await expect(app.toast("Saved a copy to Home")).toBeVisible();
  await app.toast("Saved a copy to Home").getByRole("button", { name: "Open" }).click();
  await expect(app.artifact).toContainText(/Copy · Mai Tran on Mutex/);
});

guideCase("src-copy-gone", "Original goes away", ["artifact", "sources", "people"], async ({ app }) => {
  await app.open("c0");
  await expect(app.artifact).toContainText(/original (now v\d|no longer available)/);
});

guideCase("src-import-dup", "Opening a file you already have", ["library", "files"], async ({ app, page }) => {
  await app.open("a1");
  await app.moreMenu("Export as a file");
  const download = page.waitForEvent("download");
  await app.dialog().getByRole("button", { name: "Save file" }).click();
  const saved = await download;
  // The browser keeps a download under a name of its own; the picker needs the one it was saved as.
  const file = { name: saved.suggestedFilename(), mimeType: "application/octet-stream", buffer: await readFile(await saved.path()) };
  await app.gotoLibrary();
  await app.add("Open a .cadenza file");
  const chooser = page.waitForEvent("filechooser");
  await app.dialog("Open a .cadenza file").getByText("Choose a file").click();
  await (await chooser).setFiles(file);
  await expect(page.getByText(/You already have this: Checkout redesign/)).toBeVisible();
  await expect(app.button("Add anyway")).toBeVisible();
});

guideCase("src-agent-cross", "Agents don’t cross sources", ["artifact", "sources"], async ({ app }) => {
  await app.open("u5");
  await app.moreMenu("Who can read this");
  const dialog = app.dialog("Who can read this");
  await expect(dialog).toContainText("Agents on Mutex");
  await expect(dialog).toContainText("build-1");
  await expect(dialog).not.toContainText("vm0");
  await expect(dialog).not.toContainText("macbook");
});

guideCase("src-signout", "A source signed out", ["library", "sources"], async ({ app }) => {
  await app.gotoLibrary();
  await app.moreMenu(/Mutex/);
  await app.button("Sign out").click();
  await expect(app.heading(/Mutex · Signed out/)).toBeVisible();
  await app.button("Sign in").first().click();
});

guideCase("src-share", "Share says where", ["artifact", "canvas", "sources"], async ({ app }) => {
  await app.open("u1");
  await app.moreMenu("Share");
  await expect(app.dialog(/^Share/)).toContainText(/Link on Home/);
});

guideCase("src-settings", "Settings → Sources", ["settings", "sources"], async ({ app, page }) => {
  await app.settings("sources");
  await page.getByRole("button", { name: /Mutex/ }).click();
  await expect(page.getByText("Copies you sent")).toBeVisible();
  const name = page.getByRole("textbox", { name: "Name" });
  await name.fill("Home");
  await expect(page.getByText(/already/)).toBeVisible();
  await name.fill("Mutex HQ");
  await app.gotoLibrary();
  await expect(app.heading("Mutex HQ")).toBeVisible();
});

guideCase("src-notify", "Messages name the source", ["library", "sources"], async ({ app }) => {
  await app.gotoLibrary();
  await app.arrive("src-notify", { session: "s1", title: "Source toast check", template: "release-notes" });
  await expect(app.toast(/Source toast check.*· Home/)).toBeVisible({ timeout: 15_000 });
});

guideCase("src-address", "Addresses", ["artifact", "sources"], async ({ app, page }) => {
  await app.open("a1");
  expect(page.url()).toMatch(new RegExp(`/t/${app.id("a1")}$`));
  await app.open("nb1");
  expect(page.url()).toContain("cadenza.mutex.solutions");
});
