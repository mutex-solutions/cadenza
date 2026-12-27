// A reader without the editor gets the same picture in the same paragraph.
import { createClient, uploadFiles } from "@cadenza/app-transport";
import { makeCanvas } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

test("editing a drawing in a note keeps one picture in the note and its public copy", async ({ page, cadenza }) => {
  const client = createClient({ baseUrl: cadenza.server.url, token: () => cadenza.owner.token, showsAuthors: "always" });
  const id = await makeCanvas(client, "Trip", "Station");
  const scene = { type: "excalidraw", elements: [{ id: "box", type: "rectangle", x: 0, y: 0, width: 260, height: 130 }] };
  const files = await uploadFiles(client, [
    { name: "map.excalidraw", type: "application/octet-stream", data: new Blob([JSON.stringify(scene)]) },
  ]);
  const body = "The station.\n\n![Map](map.excalidraw)\n\nMeet at the entrance.";
  await client.call("note-save", { params: { id }, body: { base_version: 1, body, files } });
  await page.goto(`/a/${id}`);
  const edit = page.getByRole("button", { name: "Edit drawing: Map" });
  await expect(edit).toBeVisible();
  expect.soft((await edit.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  expect.soft(await edit.textContent()).toBe("Edit drawing");
  expect.soft(await edit.evaluate((el) => parseFloat(getComputedStyle(el).marginBottom))).toBeGreaterThanOrEqual(12);
  await edit.click();
  const editor = page.locator(".draw-page");
  await editor
    .locator("canvas")
    .last()
    .dblclick({ position: { x: 200, y: 260 } });
  await expect.soft(editor.getByTestId("toolbar-image")).toHaveCount(0);
  await expect(editor.locator("textarea.excalidraw-wysiwyg")).toBeVisible();
  await page.keyboard.insertText("Exit");
  await page.keyboard.press("Escape");
  await editor.getByText("Done", { exact: true }).click();
  await expect(editor).toBeHidden();
  const saved = await client.call("note-text", { params: { id } });
  expect(saved.version).toBe(3);
  expect.soft(saved.files).toHaveLength(2);
  await page.reload();
  await expect(page.locator(".post-summary img")).toHaveAttribute("src", /^blob:/);
  await expect(page.locator(".post-body img")).toHaveCount(0);
  const host = cadenza.seed.host!;
  const copy = await client.call("copy-publish", { params: { id }, body: { host_id: host.id } });
  if (!copy.link) throw Error("Missing public link");
  await page.goto(new URL(copy.link, host.server.url).href);
  const picture = page.locator(".summary img");
  await expect(picture).toHaveAttribute("alt", "Map");
  await expect.poll(() => picture.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
});
