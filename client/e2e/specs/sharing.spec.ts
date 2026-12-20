import { expect, guideCase } from "../src/fixtures.ts";

// Test guide group "Sharing" (design/test-guide.html).

guideCase("sh-copy", "Public copy", ["artifact", "canvas", "sharing"], async ({ app }) => {
  await app.open("u1");
  await app.moreMenu("Share");
  const dialog = app.dialog(/^Share/);
  await expect(dialog).toContainText(/versions? behind/);
  await dialog.getByRole("button", { name: "Update copy" }).click();
  await expect(dialog).toContainText(/up to date/i);
  const sync = dialog.getByRole("switch", { name: /Keep the copy .* in sync/ });
  await sync.click();
  await expect(sync).toBeChecked();
  await sync.click();
  await dialog.getByRole("button", { name: "Remove copy" }).click();
  await app.undo();
  await expect(dialog.getByRole("button", { name: "Remove copy" })).toBeVisible();
});

guideCase("sh-new", "Make something public", ["artifact", "sharing", "library"], async ({ app }) => {
  await app.open("a5");
  await app.moreMenu("Share");
  await app
    .dialog(/^Share/)
    .getByRole("button", { name: /Publish a copy/ })
    .click();
  // The copy's link sits in a copy-link field, with where the copy is stored above it.
  await expect(
    app
      .dialog(/^Share/)
      .getByRole("textbox", { name: /^Link on / })
      .first(),
  ).toHaveValue(/\/p\//);
  await app.gotoLibrary();
  await app.pickFilter("Public");
  await expect(app.row(/Refunds by country, Q4/)).toBeVisible();
});

guideCase("sh-hosts", "Share hosts in Settings", ["settings", "sharing"], async ({ app, page }) => {
  await app.settings("sources");
  // No host keys to paste (round 1): a source is connected by a code confirmed on it.
  await expect(page.getByRole("button", { name: /Connect Cadenza Hosted/ })).toBeVisible();
  await page.getByRole("button", { name: "Connect another source" }).click();
  await expect(page.getByRole("form", { name: "Connect a source" }).getByRole("textbox", { name: "Address of the source" })).toBeVisible();
  await page.getByRole("form", { name: "Connect a source" }).getByRole("button", { name: "Cancel" }).click();
  const agents = page.getByRole("switch", { name: /Agents may publish to/ }).first();
  const was = await agents.isChecked();
  await agents.click();
  await page.reload();
  await expect(page.getByRole("switch", { name: /Agents may publish to/ }).first()).toBeChecked({ checked: !was });
  await expect(page.getByRole("switch", { name: "Keep new public copies in sync" })).toBeVisible();
});
