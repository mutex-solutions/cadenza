import { canvasBody, canvasText, expectSaved, makeCanvas, newVersion } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

// A canvas saves itself: what is typed is never lost to a dead connection, a closed tab or a second tab.

test("text typed with no connection is sent after the tab was closed", async ({ cadenza, page, context }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Written on a train", "First line.");
  await page.goto(`/a/${id}/edit`);
  await expect(canvasText(page)).toContainText("First line.");
  await context.setOffline(true);
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.insertText("\n\nTyped in a tunnel.");
  await expect(page.getByRole("button", { name: "Not saved. Try again" })).toBeVisible();
  await page.close();
  await context.setOffline(false);
  const again = await context.newPage();
  await again.goto("/");
  await expect.poll(() => canvasBody(client, id)).toContain("Typed in a tunnel.");
  await again.goto(`/a/${id}/edit`);
  await expect(canvasText(again)).toContainText("Typed in a tunnel.");
});

test("the connection comes back while the page is open: it saves by itself, with nothing to press", async ({ cadenza, page, context }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Back online", "First line.");
  await page.goto(`/a/${id}/edit`);
  await expect(canvasText(page)).toContainText("First line.");
  await context.setOffline(true);
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.insertText("\n\nKept until the network returned.");
  await expect(page.getByRole("button", { name: "Not saved. Try again" })).toBeVisible();
  await context.setOffline(false);
  await expectSaved(page);
  expect(await canvasBody(client, id)).toContain("Kept until the network returned.");
});

test("two tabs write one canvas and both keep their lines", async ({ cadenza, page, context }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Two tabs", "A shared first line.\n\nA shared last line.");
  const other = await context.newPage();
  await page.goto(`/a/${id}/edit`);
  await other.goto(`/a/${id}/edit`);
  await expect(canvasText(page)).toContainText("shared last line");
  await expect(canvasText(other)).toContainText("shared last line");

  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.insertText("\n\nFrom the first tab.");
  await expectSaved(page);
  // The second tab types without waiting to hear of the first one's save.
  await canvasText(other).click();
  await other.keyboard.press("ControlOrMeta+End");
  await other.keyboard.insertText("\n\nFrom the second tab.");
  await expectSaved(other);

  await expect.poll(() => canvasBody(client, id)).toContain("From the second tab.");
  expect(await canvasBody(client, id)).toContain("From the first tab.");
  await expect(canvasText(page)).toContainText("From the second tab.");
  await expect(canvasText(other)).toContainText("From the first tab.");
});

test("a version made elsewhere comes in while writing and the caret stays in its line", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Caret stays", "Top line.\n\nMiddle line.");
  await page.goto(`/a/${id}/edit`);
  await expect(canvasText(page)).toContainText("Middle line.");
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+Home");
  await page.keyboard.press("End");
  await page.keyboard.insertText(" and my");
  await newVersion(client, id);
  await expect(canvasText(page)).toContainText("never Grand total.", { timeout: 20_000 });
  await page.keyboard.insertText(" words");
  await expect(canvasText(page)).toContainText("Caret stays and my words");
  await expectSaved(page);
  const body = await canvasBody(client, id);
  expect(body).toContain("Say **Order total**, never Grand total.");
  expect(body).toContain("Middle line.");
});

test("leaving keeps the text as a version; versions can be shown and put back", async ({ cadenza, page }) => {
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Versions", "The first text.");
  await page.goto(`/a/${id}/edit`);
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.insertText("\n\nThe second text.");
  await expectSaved(page);
  await page.getByRole("button", { name: "Back" }).click();
  await expect(page.getByRole("main")).toContainText("The second text.");
  const view = await client.call("thread-view", { params: { id } });
  expect(view.draft?.dirty ?? false).toBe(false);
  expect(Math.max(...view.posts.map((p) => p.seq))).toBe(2);

  await page.goto(`/a/${id}/edit`);
  await page.getByRole("button", { name: /^Versions, now v2/ }).click();
  await page.getByRole("button", { name: /^v1 · / }).click();
  await expect(page.getByLabel("Versions").getByText("The first text.")).toBeVisible();
  await page.getByRole("button", { name: "Restore this version" }).click();
  await expect(page.getByText("Restored version 1 as version 3")).toBeVisible();
  await expect(canvasText(page)).not.toContainText("The second text.");
  await expect.poll(() => canvasBody(client, id)).not.toContain("The second text.");
});
