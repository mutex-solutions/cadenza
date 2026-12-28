// After Unpublish every open window says so: the globe goes, and nothing says any more that agents see it.
import { makeCanvas } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";
import { sessionCookie } from "../src/owner.ts";

test("Unpublish, Undo and Publish again are said in two windows at once", async ({ app, page, cadenza, browser }) => {
  test.setTimeout(60_000);
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Offer for Lan", "Two bags");
  const publish = () => client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
  const { link } = await publish();
  await publish();

  const second = await browser.newContext({ baseURL: cadenza.server.url, viewport: { width: 1280, height: 800 } });
  await second.addCookies([{ name: sessionCookie, value: cadenza.owner.token, url: cadenza.server.url }]);
  const library = await second.newPage();
  await library.goto("/");
  const row = library.getByRole("listitem").filter({ hasText: "Offer for Lan" });
  await expect(row.getByTitle(/, anyone with the link$/)).toBeVisible();
  await expect(row.getByTitle(/^Who can see it: you, agents see only the title/)).toBeVisible();

  await page.goto(`/a/${id}`);
  const chip = (name: string) => page.getByRole("button", { name, exact: true });
  await expect(chip("Agents see the title")).toBeVisible();
  await app.moreMenu("Unpublish");
  await expect(app.toast(/^Unpublished\. Its 2 public pages are off/)).toBeVisible();
  await expect(chip("Hidden from agents")).toBeVisible();
  await expect(app.artifact.getByText("Agents see the title")).toHaveCount(0);
  await expect(row.getByTitle("Who can see it: you", { exact: true })).toBeVisible();
  await expect(row.getByTitle(/, anyone with the link$/)).toHaveCount(0);
  await library.reload();
  await expect(row.getByTitle("Who can see it: you", { exact: true })).toBeVisible();
  await expect(row.getByTitle(/, anyone with the link$/)).toHaveCount(0);

  await app.undo();
  await expect(chip("Agents see the title")).toBeVisible();
  await expect(row.getByTitle(/, anyone with the link$/)).toBeVisible();
  await expect(row.getByTitle(/^Who can see it: you, agents see only the title/)).toBeVisible();

  // Written on, it says the same.
  await page.goto(`/a/${id}/edit`);
  await expect(chip("Published")).toBeVisible();
  await client.call("artifact-unpublish", { params: { id }, body: {} });
  await expect(chip("Hidden from agents")).toBeVisible();
  await client.call("artifact-publish", { params: { id }, body: {} });
  await expect(chip("Agents see the title")).toBeVisible();
  await expect(row.getByTitle(/^Who can see it: you, agents see only the title/)).toBeVisible();
  await expect(row.getByTitle(/, anyone with the link$/)).toHaveCount(0);

  const stranger = await browser.newContext();
  const closed = await stranger.newPage();
  expect((await closed.goto(link!))!.status()).toBe(403);
  await expect(closed.getByRole("heading")).toHaveText("This page is closed");
  await expect(closed.locator("body")).not.toContainText("Offer for Lan");
  await stranger.close();
  await second.close();
});
