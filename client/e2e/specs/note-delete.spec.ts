// Deleting a new note on its page: Undo brings back everything in it, also without a connection.
import type { Page } from "@playwright/test";
import { canvasText, writeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";

test.use({ serviceWorkers: "block" });

const toast = (page: Page) => page.locator(".toast.on");
const remove = (page: Page) => page.getByRole("button", { name: "Delete", exact: true }).click();
const undo = (page: Page) => toast(page).getByRole("button", { name: "Undo" }).click();

async function write(page: Page, text: string) {
  await page.goto("/");
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: "New note" }).click();
  await writeCanvas(page, text);
}

test("a new note deleted by one click comes back with Undo, its picture and the last letters too", async ({ page, cadenza }) => {
  const { client } = cadenza.owner;
  await write(page, "Trip\nThe station.");
  const map = { name: "map.png", mimeType: "image/png", buffer: greyPng(20, 20) };
  await page.getByLabel("Choose pictures").setInputFiles(map);
  await expect(canvasText(page).locator("img:not(.cm-widgetBuffer)")).toHaveCount(1);
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.insertText("\nTyped right before.");
  await remove(page);
  await expect(toast(page)).toContainText("Deleted “Trip”");
  expect((await client.call("drafts", {})).drafts).toEqual([]);
  await undo(page);
  await expect(toast(page)).toContainText("“Trip” is back, for only you");
  const { items } = await client.call("library", {});
  expect(items.map((i) => i.title)).toEqual(["Trip"]);
  const { body, files } = await client.call("note-text", { params: { id: items[0]!.id } });
  expect(body).toContain("The station.");
  expect(body).toContain("Typed right before.");
  expect(files).toHaveLength(1);
  expect((await client.call("artifact-access", { params: { id: items[0]!.id } })).rule).toBe("owner");
  await page.getByText("Trip", { exact: true }).first().click();
  await expect(page.getByText("Typed right before.")).toBeVisible();
});

test("Undo without a connection keeps the note, and it is on the server once the connection is back", async ({
  page,
  context,
  cadenza,
}) => {
  const { client } = cadenza.owner;
  await write(page, "Offline\nKeep me.");
  await remove(page);
  await expect(toast(page)).toContainText("Deleted “Offline”");
  await context.setOffline(true);
  await undo(page);
  await expect(toast(page)).toContainText("“Offline” is back. Saved in this browser.");
  await context.setOffline(false);
  const titles = async () => (await client.call("library", {})).items.map((i) => i.title);
  await expect.poll(titles, { timeout: 15_000 }).toEqual(["Offline"]);
});
