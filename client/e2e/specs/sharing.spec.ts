import { makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, guideCase } from "../src/fixtures.ts";

// Test guide group "Sharing".

guideCase("sh-copy", "Public copy", ["artifact", "canvas", "sharing"], async ({ page, app, cadenza }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Public copy rules", "# Public copy rules");
  await client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
  await newVersion(client, id);
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  const dialog = app.dialog(/^Share/);
  await expect(dialog).toContainText("1 version behind");
  await dialog.getByRole("button", { name: "Update to version 2" }).click();
  await expect(dialog).toContainText("version 2 · up to date");
  const sync = dialog.getByRole("switch", { name: /Keep the copy .* up to date/ });
  await app.setSwitch(sync, true);
  await app.setSwitch(sync, false);
  // Removing asks first: it has no Undo.
  await dialog.getByRole("button", { name: "Remove link" }).click();
  const ask = dialog.getByRole("group", { name: "Remove link" });
  await expect(ask).toContainText("The link stops working. People who already opened it may have kept what they saw.");
  await ask.getByRole("button", { name: "Cancel" }).click();
  await dialog.getByRole("button", { name: "Remove link" }).click();
  await ask.getByRole("button", { name: "Remove link" }).click();
  await expect(dialog.getByRole("button", { name: "Create link on Mutex share" })).toBeVisible();
});

guideCase("sh-new", "Make something public", ["artifact", "sharing", "library"], async ({ app }) => {
  await app.open("a5");
  await app.moreMenu("Share");
  await app
    .dialog(/^Share/)
    .getByRole("button", { name: /^Create link on / })
    .click();
  await expect(app.dialog(/^Share/).getByRole("textbox", { name: /^Public link on / })).toHaveValue(/\/p\//);
  await app.gotoLibrary();
  await app.pickFilter("Public");
  await expect(app.row(/Refunds by country, Q4/)).toBeVisible();
});

guideCase("sh-hosts", "Share hosts in Settings", ["settings", "sharing"], async ({ app, page }) => {
  await app.settings("sources");
  // No host keys to paste: a source is connected by a code confirmed on it.
  await expect(page.getByRole("button", { name: /Connect Cadenza Hosted/ })).toBeVisible();
  await page.getByRole("button", { name: "Connect another source" }).click();
  await expect(page.getByRole("form", { name: "Connect a source" }).getByRole("textbox", { name: "Address of the source" })).toBeVisible();
  await page.getByRole("form", { name: "Connect a source" }).getByRole("button", { name: "Cancel" }).click();
  const agents = page.getByRole("switch", { name: /Agents may publish to/ }).first();
  const was = await agents.isChecked();
  await agents.click();
  // The switch moves once the server has saved it; a reload before that would cut the save off.
  await expect(agents).toBeChecked({ checked: !was });
  await page.reload();
  await expect(page.getByRole("switch", { name: /Agents may publish to/ }).first()).toBeChecked({ checked: !was });
  await expect(page.getByRole("switch", { name: "Keep new public copies up to date" })).toBeVisible();
});
