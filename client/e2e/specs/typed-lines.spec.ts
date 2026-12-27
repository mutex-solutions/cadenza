// What a person types keeps its lines wherever it shows, and a note is found and called by its words while it is written.
import { canvasText, expectSaved, makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest, test } from "../src/fixtures.ts";
import { artifacts } from "../src/scenario.ts";

test("a page made from a template shows each line typed, in the preview and on the page", async ({ page }) => {
  await page.goto("/templates/new/template/decision");
  await page.getByRole("textbox", { name: /^Title/ }).fill("Queue");
  await page.getByRole("textbox", { name: /^Decision/ }).fill("Row one\nRow two");
  await page.getByRole("textbox", { name: /^Why/ }).fill("It lasts");
  await expect.poll(() => page.locator(".pane-page").innerText()).toMatch(/Row one\n+Row two/);
  await page.getByRole("button", { name: "Create" }).click();
  await page.waitForURL(/\/a\//);
  await expect.poll(() => page.locator("main").innerText()).toMatch(/Row one\n+Row two/);
});

test("an answer shows each line you wrote", async ({ app, page }) => {
  await app.arrive("ask-q", { ...artifacts.a3, title: "Queue for refunds" });
  await app.open("ask-q");
  await page.getByRole("radio", { name: /Asynq/ }).click();
  await page.getByRole("textbox", { name: /note/i }).first().fill("Line 1\nLine 2\n\nLine 4");
  await page.getByRole("button", { name: /^Send/ }).first().click();
  const card = app.card(/You answered/);
  await expect(card).toContainText("Line 4");
  expect(await card.innerText()).toContain("Line 1\nLine 2\n\nLine 4");
});

test("a note is found by its words while it is written, and called by its first line", async ({ page, context }) => {
  await page.goto("/new");
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.press("Enter");
  await page.keyboard.insertText("Zebra1\nmilk");
  await expectSaved(page);
  const other = await context.newPage();
  await other.goto("/");
  const row = other.getByRole("link", { name: "Zebra1, Only you" });
  await expect(row).toBeVisible();
  for (const words of ["zebra1", "MILK"]) {
    await other.getByRole("searchbox", { name: "Find an artifact" }).fill(words);
    await expect(other.getByText(new RegExp(`^1 of \\d+ match “${words}”$`))).toBeVisible();
    await expect(row).toBeVisible();
  }
  await other.getByRole("searchbox", { name: "Find an artifact" }).fill("walrus");
  await expect(other.getByText("Nothing matches “walrus”.")).toBeVisible();
});

peopleTest("an invitation says who sent it and until when, and its card when it came", async ({ app, page, cadenza }) => {
  const { owner, people } = cadenza;
  const lan = await people!.arrive("lan@acme.dev");
  const id = await makeCanvas(owner.client, "Secret title", "Two bags");
  const before = people!.sink.mail.length;
  await owner.client.call("share-give", { params: { id }, body: { to: "lan@acme.dev", role: "view" } });
  const link = await people!.sink.linkFor("lan@acme.dev", "/invites/", before);
  await app.become(lan.token);
  await page.goto(link);
  await expect(page.getByRole("heading", { name: / shared something with you$/ })).not.toContainText("Someone");
  await expect(page.getByText(/The invitation expires on \d+ \w+ \d{4} UTC\./)).toBeVisible();
  await page.getByRole("button", { name: "Get it" }).click();
  const card = page.getByRole("region", { name: "Share requests" }).getByRole("listitem");
  await expect(card).toContainText("just now");
  await expect(card).not.toContainText("Secret title");
});
