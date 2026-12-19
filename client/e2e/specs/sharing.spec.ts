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
  await expect(app.dialog(/^Share/).getByRole("link", { name: /\/p\// })).toBeVisible();
  await app.gotoLibrary();
  await app.pickFilter("Public");
  await expect(app.row(/Refunds by country, Q4/)).toBeVisible();
});

guideCase("sh-hosts", "Share hosts in Settings", ["settings", "sharing"], async ({ app, page }) => {
  await app.settings("sources");
  // The form opens from its button (the mock's Add a share host sheet) and also takes the host key made on that host.
  await page.getByRole("button", { name: "Add a share host" }).first().click();
  const form = page.getByRole("form", { name: "Add a share host" });
  await form.getByRole("textbox", { name: "Address of the share host" }).fill("https://share.example.com");
  await form.getByRole("textbox", { name: "Host key" }).fill("cz_hk_e2e-not-a-real-key");
  await form.getByRole("textbox", { name: /^Name/ }).fill("Example share");
  await form.getByRole("button", { name: "Add a share host" }).click();
  await expect(page.getByRole("switch", { name: "Agents may publish to Example share" })).toBeVisible();
  const agents = page.getByRole("switch", { name: /Agents may publish to/ }).first();
  const was = await agents.isChecked();
  await agents.click();
  await page.reload();
  await expect(page.getByRole("switch", { name: /Agents may publish to/ }).first()).toBeChecked({ checked: !was });
  await expect(page.getByRole("switch", { name: "Keep new public copies in sync" })).toBeVisible();
});
