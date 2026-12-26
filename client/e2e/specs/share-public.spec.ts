// The real server and its own web app must agree that sharing the original is available.
import { makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";

// The server doesn't name "share" in its features yet: the real Share stays off until the lead turns that last switch on.
test.fixme("Share on a Public server offers the artifact itself", async ({ app, page, cadenza }) => {
  const id = await makeCanvas(cadenza.owner.client, "Team notes", "Two bags");
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  const sheet = app.dialog("Team notes");
  await expect(sheet.getByRole("radio", { name: "Send a copy" })).toBeVisible();
  await expect(sheet.getByRole("radio", { name: "Share", exact: true })).toBeVisible();
});

test("Delete warns that Undo will not bring back people or share links", async ({ app, page, cadenza }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Team notes", "Two bags");
  const reader = await cadenza.people!.join("sam", "Sam");
  await client.call("share-give", { params: { id }, body: { to: "@sam", role: "view" } });
  await reader.client.call("shared-decide", { params: { id }, body: { decision: "once" } });
  await client.call("share-link-create", { params: { id }, body: { role: "view", send_id: "team-link" } });
  await app.serverNames("share");
  await page.goto(`/a/${id}`);
  await expect(page.getByRole("button", { name: "Shared with 1" })).toBeVisible();
  await app.moreMenu("Delete");
  const dialog = app.dialog("Delete “Team notes”?");
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(/undo|restor/i);
  await expect(dialog).toContainText(/people|access/i);
  await expect(dialog).toContainText(/links/i);
});
