// After an admin takes a public page down, every open window of its owner says so, and again when it is restored.
import { makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";
import { sessionCookie } from "../src/owner.ts";

test("a takedown and its undo are said in the owner's library, Share and editor at once", async ({ cadenza, browser }) => {
  test.setTimeout(60_000);
  const admin = cadenza.owner.client;
  const sam = await cadenza.people!.join("sam", "Sam");
  const id = await makeCanvas(sam.client, "Offer for Lan", "Two bags");
  const here = await sam.client.call("share-host-here");
  const { link } = await sam.client.call("copy-publish", { params: { id }, body: { host_id: here.id } });

  const windows = await browser.newContext({ baseURL: cadenza.server.url, viewport: { width: 1280, height: 800 } });
  await windows.addCookies([{ name: sessionCookie, value: sam.token, url: cadenza.server.url }]);
  const [library, share, editor] = [await windows.newPage(), await windows.newPage(), await windows.newPage()];
  await library.goto("/");
  const row = library.getByRole("listitem").filter({ hasText: "Offer for Lan" });
  await expect(row.getByTitle(/, anyone with the link$/)).toBeVisible();
  await editor.goto(`/a/${id}/edit`);
  const published = editor.getByRole("button", { name: "Published", exact: true });
  await expect(published).toBeVisible();
  await share.goto(`/a/${id}`);
  await share.getByRole("main").getByRole("button", { name: "More", exact: true }).click();
  await share.getByRole("menuitem", { name: /^Share/ }).click();
  await share.getByRole("radio", { name: "Publish" }).click();
  await share.getByRole("button", { name: /^Public pages/ }).click();
  await share.getByRole("button", { name: /^Page on / }).click();
  const sheet = share.locator(".share-sheet");
  await expect(sheet).toContainText("Anyone with the link can view");

  const report = await admin.call("report", {
    body: { url: link!, reason: "phishing", name: "Bao", email: "bao@example.com", details: "Asks for passwords" },
  });
  const decide = (action: string) => admin.call("report-decide", { params: { id: report.id }, body: { action } });
  await decide("disable");
  await expect.soft(sheet).toContainText("An admin took it down after a report.");
  await expect.soft(row.getByTitle(/, anyone with the link$/)).toHaveCount(0);
  await expect.soft(published).toHaveCount(0);

  await decide("restore");
  await expect.soft(sheet).toContainText("Anyone with the link can view");
  await expect.soft(row.getByTitle(/, anyone with the link$/)).toBeVisible();
  await expect.soft(published).toBeVisible();
  await windows.close();
});
