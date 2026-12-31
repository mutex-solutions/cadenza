// The same drawing twice in a note: each is edited by itself, and both stay pictures for readers.
import { createClient, uploadFiles } from "@cadenza/app-transport";
import type { Page } from "@playwright/test";
import { makeCanvas } from "../src/canvas.ts";
import { expect, test, type Cadenza } from "../src/fixtures.ts";

const scene = { type: "excalidraw", elements: [{ id: "box", type: "rectangle", x: 0, y: 0, width: 260, height: 130 }] };
const both = "Start.\n\n![Map](drawing.excalidraw)\n\nThen.\n\n![Map](copy.excalidraw)";
const clientOf = (cadenza: Cadenza) =>
  createClient({ baseUrl: cadenza.server.url, token: () => cadenza.owner.token, showsAuthors: "always" });

/** A note with the drawing under two names, and its picture once. */
async function twins(cadenza: Cadenza) {
  const client = clientOf(cadenza);
  const id = await makeCanvas(client, "Trip", "Start.");
  const up = (name: string, type: string, data: BlobPart) => uploadFiles(client, [{ name, type, data: new Blob([data]) }]);
  const [first] = await up("drawing.excalidraw", "application/octet-stream", JSON.stringify(scene));
  const files = [first!, { ...first!, name: "copy.excalidraw" }];
  await client.call("note-save", { params: { id }, body: { base_version: 1, body: both, files } });
  return { client, id, files, up };
}

async function edit(page: Page, nth: number, words: string) {
  await page.getByRole("button", { name: "Edit drawing: Map" }).nth(nth).click();
  const editor = page.locator(".draw-page");
  await editor
    .locator("canvas")
    .last()
    .dblclick({ position: { x: 200, y: 260 } });
  await expect(editor.locator("textarea.excalidraw-wysiwyg")).toBeVisible();
  await page.keyboard.insertText(words);
  await page.keyboard.press("Escape");
  await editor.getByText("Done", { exact: true }).click();
  await expect(editor).toBeHidden();
}

/** The public page's pictures, each loaded, by address; and how many files it links instead. */
async function published(page: Page, link: string) {
  await page.goto(link);
  const pictures = page.locator(".summary img");
  await expect(pictures).toHaveCount(2);
  for (const one of await pictures.all())
    await expect.poll(() => one.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  await expect(page.getByRole("link", { name: /excalidraw/ })).toHaveCount(0);
  return pictures.evaluateAll((all) => all.map((img) => (img as HTMLImageElement).src));
}

test("each of two equal drawings is edited by itself, also from two devices, and readers see both", async ({ page, context, cadenza }) => {
  const { client, id, files } = await twins(cadenza);
  const other = await context.newPage();
  for (const p of [page, other]) {
    await p.goto(`/a/${id}`);
    await expect(p.getByRole("button", { name: "Edit drawing: Map" })).toHaveCount(2);
  }
  const hashes = async () =>
    (await client.call("note-text", { params: { id } })).files.filter((f) => /excalidraw$/.test(f.name)).map((f) => f.sha256);
  const before = files.map((f) => f.sha256);

  await edit(page, 0, "First");
  const one = await hashes();
  expect(one[0]).not.toBe(before[0]);
  expect(one[1]).toBe(before[1]);
  await edit(other, 1, "Second");
  const two = await hashes();
  expect(two[0]).toBe(one[0]);
  expect(two[1]).not.toBe(before[1]);

  const host = cadenza.seed.host!;
  const { link } = await client.call("copy-publish", { params: { id }, body: { host_id: host.id } });
  expect(new Set(await published(page, new URL(link!, host.server.url).href)).size).toBe(2);
});

test("a drawing whose picture an older app replaced is a picture for readers again", async ({ page, cadenza }) => {
  const { client, id, files, up } = await twins(cadenza);
  const png = await page.screenshot();
  const [old] = await up(`drawing-${files[0]!.sha256}.png`, "image/png", new Uint8Array(png));
  const [changed] = await up(
    "copy.excalidraw",
    "application/octet-stream",
    JSON.stringify({ ...scene, elements: [{ ...scene.elements[0], id: "b" }] }),
  );
  await page.setContent("<h1>Changed</h1>");
  const [fresh] = await up(`drawing-${changed!.sha256}.png`, "image/png", new Uint8Array(await page.screenshot()));
  const save = (base_version: number, files: (typeof old)[]) =>
    client.call("note-save", { params: { id }, body: { base_version, body: both, files: files.map((f) => f!) } });
  await save(2, [files[0], old, files[1]]);
  await save(3, [files[0], fresh, changed]);

  const host = cadenza.seed.host!;
  const { link } = await client.call("copy-publish", { params: { id }, body: { host_id: host.id } });
  expect(new Set(await published(page, new URL(link!, host.server.url).href)).size).toBe(2);
  expect((await client.call("note-text", { params: { id } })).files).toHaveLength(3);
});
