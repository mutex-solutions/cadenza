// The trace: who did what on your artifact and when, from the ⋯ menu, for you alone.
import { makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";
import { axeProblems } from "../src/ui/axe.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

test("the owner reads what was done, page by page; nobody else and no older server has the row", async ({ app, page, cadenza }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Offer", "# Offer");
  await newVersion(client, id);
  await client.call("copy-send", { params: { id }, body: { to: "@mai" } });
  for (let n = 1; n <= 60; n++) await client.call("artifact-rename", { params: { id }, body: { title: `Offer ${n}` } });

  await app.serverWithout("share");
  await page.goto(`/a/${id}`);
  await app.more.click();
  await expect(page.getByRole("menuitem", { name: "Rename" })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: /^Trace/ })).toHaveCount(0);

  await page.unroute("**/api/v1/version");
  await page.goto(`/a/${id}`);
  await app.moreMenu(/^Trace/);
  const dialog = app.dialog("Trace of “Offer 60”");
  const lines = dialog.getByRole("listitem");
  await expect(lines).toHaveCount(50);
  await expect(lines.first()).toHaveText(/^\d\d:\d\dYou renamed it$/);
  await dialog.getByRole("button", { name: "Show earlier" }).press("Enter");
  await expect(lines).toHaveCount(64);
  await expect(lines.nth(50)).toBeFocused();
  await expect(lines.nth(60)).toHaveText(/You sent a copy of version 2 to @mai$/);
  await expect(lines.nth(61)).toHaveText(/You changed the text\u00a0· version 2$/);
  await expect(lines.nth(62)).toHaveText(/You changed which agents can read it$/);
  await expect(lines.nth(63)).toHaveText(/You added version 1$/);
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    expect(await axeProblems(page)).toEqual([]);
  }
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(app.more).toBeFocused();

  const eve = await cadenza.people!.join("eve", "Eve");
  await expect(eve.client.call("trace", { params: { id } })).rejects.toMatchObject({ kind: "not_found" });
});

test("a long title leaves room for trace entries at double text size", async ({ app, page, cadenza }) => {
  const title = "Kế hoạch khảo sát Hội An — lịch trình, chi phí và những việc cần chuẩn bị trước ngày khởi hành";
  const id = await makeCanvas(cadenza.owner.client, title, "# Trip");
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/a/${id}`);
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  await app.moreMenu(/^Trace/);
  const dialog = app.dialog(`Trace of “${title}”`);
  const event = dialog.getByRole("listitem").first();
  await event.scrollIntoViewIfNeeded();
  await expect(event).toBeInViewport({ ratio: 1 });
  await expect(dialog.getByRole("button", { name: "Close" })).toBeInViewport();
});
