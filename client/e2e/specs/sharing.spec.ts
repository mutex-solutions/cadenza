import { makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, guideCase } from "../src/fixtures.ts";
import { allowClipboard } from "../src/clipboard.ts";

// Test guide group "Sharing".

guideCase("sh-copy", "Public copy", ["artifact", "canvas", "sharing"], async ({ page, app, cadenza }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Public copy rules", "# Public copy rules");
  await client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
  await newVersion(client, id);
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  await app.share.getByRole("radio", { name: "Publish" }).click();
  await expect(app.share).toContainText("Version 1 is public");
  await expect(app.share).toContainText("You are at version 2.");
  await app.share.getByRole("button", { name: "Update", exact: true }).click();
  await expect(app.share).toContainText("Version 2 is public");
  for (const on of [true, false]) {
    await app.share.getByRole("button", { name: "Change the end and more" }).click();
    await app.setSwitch(app.dialog("Change").getByRole("switch", { name: /^Keep up to date/ }), on);
    await app.dialog("Change").getByRole("button", { name: "Done" }).click();
    await expect(app.dialog("Change")).toHaveCount(0);
    await expect.poll(async () => (await client.call("artifact-copies", { params: { id } })).copies[0]?.sync).toBe(on ? "auto" : "manual");
  }
  // Unpublishing asks first: it has no Undo.
  await app.share.getByRole("button", { name: /^Public pages/ }).click();
  await app.share.getByRole("button", { name: /^Page on Mutex share/ }).click();
  await app.share.getByRole("button", { name: /^Unpublish/ }).click();
  const ask = app.dialog("Unpublish this page?");
  await expect(ask).toContainText("The link stops working for good. People who opened it may have saved it. Your artifact isn't changed.");
  await ask.getByRole("button", { name: "Cancel" }).click();
  await app.share.getByRole("button", { name: /^Unpublish/ }).click();
  await ask.getByRole("button", { name: "Unpublish" }).click();
  await app.share.getByRole("button", { name: "Back" }).click();
  await expect(app.share.getByRole("button", { name: "Publish and copy link" })).toBeVisible();
});

guideCase("sh-new", "Make something public", ["artifact", "sharing", "library"], async ({ app, context }) => {
  await allowClipboard(context);
  await app.open("a5");
  await app.moreMenu("Share");
  await app.share.getByRole("radio", { name: "Publish" }).click();
  await app.share.getByRole("button", { name: "Publish and copy link" }).click();
  await expect(app.share.getByRole("button", { name: "Copied" })).toBeVisible();
  expect(await app.page.evaluate(() => navigator.clipboard.readText())).toMatch(/\/p\//);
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
  const agents = page.getByRole("switch", { name: /Agents can publish to/ }).first();
  const was = await agents.isChecked();
  await agents.click();
  // The switch moves once the server has saved it; a reload before that would cut the save off.
  await expect(agents).toBeChecked({ checked: !was });
  await page.reload();
  await expect(agents).toBeChecked({ checked: !was });
  await expect(page.getByRole("switch", { name: "Keep new public pages up to date" })).toBeVisible();
});
