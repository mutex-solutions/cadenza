// A reader without the editor gets the same picture in the same paragraph.
import { createClient, uploadFiles } from "@cadenza/app-transport";
import { canvasText, expectSaved, makeCanvas } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

const scene = { type: "excalidraw", elements: [{ id: "box", type: "rectangle", x: 0, y: 0, width: 260, height: 130 }] };

test("editing a drawing in a note keeps one picture in the note and its public copy", async ({ page, cadenza }) => {
  const client = createClient({ baseUrl: cadenza.server.url, token: () => cadenza.owner.token, showsAuthors: "always" });
  const id = await makeCanvas(client, "Trip", "Station");
  const files = await uploadFiles(client, [
    { name: "map.excalidraw", type: "application/octet-stream", data: new Blob([JSON.stringify(scene)]) },
  ]);
  const body = "The station.\n\n![Map](map.excalidraw)\n\nMeet at the entrance.";
  await client.call("note-save", { params: { id }, body: { base_version: 1, body, files } });
  await page.goto(`/a/${id}/edit`);
  const map = canvasText(page).getByRole("img", { name: "Map" });
  await expect.poll(() => map.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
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

for (const how of ["Picture", "drop", "New drawing"]) {
  test(`insert a drawing in a note with ${how}`, async ({ page, cadenza }) => {
    const client = createClient({ baseUrl: cadenza.server.url, token: () => cadenza.owner.token, showsAuthors: "always" });
    await page.goto("/new");
    const text = canvasText(page);
    await text.focus();
    await page.keyboard.insertText("Trip\nStation");
    const data = JSON.stringify(scene);
    if (how === "Picture") {
      const picker = page.getByLabel("Choose pictures");
      await expect(picker).toHaveAttribute("accept", /\.excalidraw/);
      await picker.setInputFiles({ name: "route.excalidraw", mimeType: "application/octet-stream", buffer: Buffer.from(data) });
    } else if (how === "drop") {
      await text.evaluate((el, data) => {
        const files = new DataTransfer();
        files.items.add(new File([data], "route.excalidraw"));
        el.dispatchEvent(new DragEvent("drop", { dataTransfer: files, bubbles: true, cancelable: true }));
      }, data);
    } else {
      const create = page.getByRole("button", { name: /New drawing/ });
      await expect(create).toBeVisible();
      await create.click();
      const board = page.locator(".draw-page");
      await board
        .locator("canvas")
        .last()
        .dblclick({ position: { x: 180, y: 240 } });
      await expect(board.locator("textarea.excalidraw-wysiwyg")).toBeVisible();
      await page.keyboard.insertText("Station");
      await page.keyboard.press("Escape");
      await board.getByText("Done", { exact: true }).click();
    }
    const drawing = text.getByRole("img", { name: "Drawing" });
    await expect(drawing).toBeVisible();
    await expect.poll(() => drawing.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
    await expectSaved(page);
    const { files, body } = await client.call("draft", { params: { id: page.url().split("/").pop()! } });
    expect(files).toHaveLength(2);
    const [file, preview] = files;
    expect(file?.name).toMatch(/\.excalidraw$/);
    expect(preview?.name).toMatch(new RegExp(`^drawing-${file?.sha256}\\.(webp|png)$`));
    expect(body).toContain(`![Drawing](${file?.name})`);
    expect(body).not.toContain(preview!.name);
    await page.reload();
    await expect(drawing).toBeVisible();
    await expect.poll(() => drawing.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
    await expect(text).toContainText("Station");
  });
}

test("a drawing put into a note takes its room at once: no Markdown shows, and the text below moves once", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/new");
  const text = canvasText(page);
  await text.focus();
  await page.keyboard.insertText("Trip\nStation\n\nGa Đà Nẵng.");
  await expectSaved(page);
  await page.keyboard.press("ArrowUp");
  // Hold reads, not the uploads of the drawing and its preview. The local picture must stand on its own.
  let release!: () => void;
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route(/\/(blob|api\/v1\/files)\//, async (route) => {
    if (route.request().method() === "GET") await held;
    await route.continue();
  });
  await text.evaluate((el) => {
    const seen = { markdown: false, tops: [] as number[] };
    Object.assign(window, { seen });
    const look = () => {
      const lines = [...el.querySelectorAll<HTMLElement>(".cm-line")];
      seen.markdown ||= lines.some((l) => l.textContent?.includes("excalidraw"));
      const below = lines.find((l) => l.textContent?.includes("Ga Đà Nẵng"));
      const top = below && Math.round(below.getBoundingClientRect().top - el.getBoundingClientRect().top);
      if (top !== undefined && Math.abs(top - (seen.tops.at(-1) ?? -9)) > 1) seen.tops.push(top);
      requestAnimationFrame(look);
    };
    look();
  });
  const drawing = text.getByRole("img", { name: "Drawing" });
  // Saved can still describe the text alone while the editor imports the file.
  const saved = page.waitForResponse((r) => r.url().endsWith("/api/v1/drafts") && !!r.request().postData()?.includes(".excalidraw"));
  try {
    await page
      .getByLabel("Choose pictures")
      .setInputFiles({ name: "route.excalidraw", mimeType: "application/octet-stream", buffer: Buffer.from(JSON.stringify(scene)) });
    await saved;
    await expect(drawing).toBeVisible();
    await expectSaved(page);
  } finally {
    release();
  }
  await drawing.evaluate(async (img: HTMLImageElement) => {
    await img.decode();
    await new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())));
  });
  const seen = await page.evaluate(() => (window as unknown as { seen: { markdown: boolean; tops: number[] } }).seen);
  expect(seen.markdown).toBe(false);
  expect(seen.tops, "where the text below stood: before, and with the drawing").toHaveLength(2);
});
