// The link in an emailed invitation after its owner unpublished the artifact and pressed Undo.
import { makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";
import { sessionCookie } from "../src/owner.ts";

test("Undo opens the link in the email again for who came by it, and for nobody else", async ({ app, page, cadenza, browser }) => {
  test.setTimeout(60_000);
  const { owner, people, server } = cadenza;
  const { sink } = people!;
  const id = await makeCanvas(owner.client, "Offer for Lan", "Two bags");
  const before = sink.mail.length;
  const lan = await people!.join("lan", "Lan Pham");
  await owner.client.call("share-give", { params: { id }, body: { to: "lan@acme.dev", role: "view" } });
  const link = await sink.linkFor("lan@acme.dev", "/invites/", before);
  const context = await browser.newContext({ baseURL: server.url });
  await context.addCookies([{ name: sessionCookie, value: lan.token, url: server.url }]);
  const guest = await context.newPage();
  const get = guest.getByRole("button", { name: "Get it" });
  const card = guest.getByRole("region", { name: "Share requests" }).getByRole("listitem");
  const comesIn = async () => {
    await guest.goto(link);
    await get.click();
    await card.getByRole("button", { name: "Accept once" }).click();
    await expect(card).toHaveCount(0);
    await guest.goto(`/a/${id}`);
    await expect(guest.getByRole("heading", { name: "Offer for Lan" }).first()).toBeVisible();
  };
  await comesIn();
  await lan.client.call("shared-leave", { params: { id } });

  await page.goto(`/a/${id}`);
  await app.moreMenu("Unpublish");
  await expect(app.toast(/^Unpublished/)).toBeVisible();
  expect((await guest.goto(link))!.status()).toBe(404);
  const undone = page.waitForResponse((r) => r.request().method() === "POST" && r.url().endsWith("/publish"));
  await app.undo();
  expect((await undone).ok()).toBe(true);
  const mails = sink.mail.length;
  await comesIn();
  expect(sink.mail).toHaveLength(mails);

  const mai = await people!.join("mai", "Mai Tran");
  await context.addCookies([{ name: sessionCookie, value: mai.token, url: server.url }]);
  await guest.goto(link);
  await get.click();
  await expect(guest.getByRole("heading")).toHaveText("This invitation is for another email");
  await context.close();
});
