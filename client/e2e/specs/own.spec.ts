import { canvasText, writeCanvas } from "../src/canvas.ts";
import { expect, guideCase } from "../src/fixtures.ts";

// Test guide group "Your artifacts".

guideCase("own-canvas", "New note", ["library", "canvas"], async ({ app, page }) => {
  await app.gotoLibrary();
  await app.add("New note");
  await writeCanvas(page, "E2E canvas\n# Hello\n\nWritten by the e2e run.");
  // Nothing to publish: what was typed is there after a reload, and leaving keeps it as the first version.
  await page.reload();
  await expect(canvasText(page)).toContainText("Written by the e2e run.");
  await page.getByRole("button", { name: /^‹ (Back|Library)$/ }).click();
  await app.gotoLibrary();
  await app.row(/^E2E canvas, from you, .*Note/).click();
  await expect(app.crumbs).toContainText("E2E canvas");
  expect(page.url()).toMatch(/\/a\/[^/]+$/);
  await expect(app.artifact.getByRole("heading", { name: "Hello" })).toBeVisible();
});

guideCase("own-edit", "Edit a shared canvas", ["artifact", "canvas"], async ({ app, page }) => {
  await app.open("u1");
  await app.button("Edit").click();
  await expect(canvasText(page)).toBeVisible();
  await expect(page.locator(".cz-note-access")).toContainText(/can read|can edit|Only you|Agents see the title|Published/);
  await page.getByRole("button", { name: "Back" }).click();
  await expect(app.button("Edit")).toBeVisible();
});

guideCase("own-manage", "Rename, unpublish, delete", ["artifact", "canvas"], async ({ app, page }) => {
  await app.open("u3");
  await app.moreMenu("Rename");
  await app.dialog().getByRole("textbox").fill("brand-guide v2.pdf");
  await app.dialog().getByRole("button", { name: "Save" }).click();
  await expect(app.crumbs).toContainText("brand-guide v2.pdf");
  await app.undo();
  await expect(app.crumbs).toContainText("brand-guide.pdf");
  await app.moreMenu("Unpublish");
  await expect(app.toast(/Unpublished/)).toBeVisible();
  await app.undo();
  await app.moreMenu("Delete");
  await app.dialog().getByRole("button", { name: "Delete" }).click();
  await expect(app.heading(/^Library/)).toBeVisible();
  await app.undo();
  await expect(app.row(/brand-guide\.pdf/)).toBeVisible();
  expect(page.url()).not.toContain("/a/");
});

guideCase("acc-levels", "What agents read without asking", ["settings", "artifact"], async ({ app, page }) => {
  await app.settings("access");
  const levels = page.getByRole("group", { name: "What agents can read without asking" });
  await expect(levels.getByRole("radio")).toHaveCount(4);
  await expect(levels.getByRole("radio", { name: /Same computer/ })).toBeChecked();
  for (const name of [/^1\. Own work/, /^3\. All agents' work/, /^4\. Everything/]) {
    await app.choose(levels.getByRole("radio", { name }));
    await app.undo();
    await expect(levels.getByRole("radio", { name: /Same computer/ })).toBeChecked();
  }
  await app.open("a1");
  await app.moreMenu("Agent access");
  await expect(app.dialog("Agent access")).toContainText("Same computer");
});

guideCase("own-who", "Agent access", ["artifact", "canvas"], async ({ app, page }) => {
  await app.open("u1");
  await app.moreMenu("Agent access");
  const dialog = app.dialog("Agent access");
  await app.choose(dialog.getByRole("radio", { name: "Only you" }));
  await page.keyboard.press("Escape");
  await expect(app.artifact).toContainText("Agents see the title");
  await app.moreMenu("Agent access");
  const hidden = dialog.getByRole("switch", { name: "Hide from agents" });
  await app.setSwitch(hidden, true);
  await expect(dialog).toContainText("Agents that can't read it don't know it exists.");
  await app.setSwitch(hidden, false);
  await app.choose(dialog.getByRole("radio", { name: /Follow my access level/ }));
});
