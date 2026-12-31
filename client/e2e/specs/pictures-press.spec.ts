// A press on a paragraph under pictures and a drawing puts the caret there, and what is typed goes in there.
import { createClient, uploadFiles } from "@cadenza/app-transport";
import { canvasText, expectSaved, makeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";

const scene = { type: "excalidraw", elements: [{ id: "box", type: "rectangle", x: 0, y: 0, width: 260, height: 130 }] };
const WORDS = ["bravo", "charlie", "delta", "echo", "foxtrot"];

for (const width of [390, 1280]) {
  test(`words go in where one pressed, under five pictures and a drawing, ${width} px wide`, async ({ page, cadenza }) => {
    const client = createClient({ baseUrl: cadenza.server.url, token: () => cadenza.owner.token, showsAuthors: "always" });
    await page.setViewportSize({ width, height: 1400 });
    const id = await makeCanvas(client, "Trip", "start");
    const pictures = Array.from({ length: 5 }, (_, i) => ({
      name: `p${i + 1}.png`,
      type: "image/png",
      data: new Blob([new Uint8Array(greyPng(200 + i, 60))]),
    }));
    const files = await uploadFiles(client, [
      ...pictures,
      { name: "map.excalidraw", type: "application/octet-stream", data: new Blob([JSON.stringify(scene)]) },
    ]);
    const shown = files.map((f) => `![Picture](${f.name})`);
    // The drawing between the pictures.
    shown.splice(2, 0, ...shown.splice(5, 1));
    await client.call("note-save", { params: { id }, body: { base_version: 1, body: [...shown, ...WORDS].join("\n\n"), files } });
    await page.goto(`/a/${id}/edit`);
    const drawn = canvasText(page).getByRole("img", { name: "Picture" });
    await expect(drawn).toHaveCount(6);
    await expect
      .poll(() => drawn.evaluateAll((all) => (all as HTMLImageElement[]).every((img) => img.complete && img.naturalWidth > 0)))
      .toBe(true);
    for (const word of WORDS) {
      const line = canvasText(page).locator(".cm-line").filter({ hasText: word });
      const { height } = (await line.boundingBox())!;
      await line.click({ position: { x: 2, y: height / 2 } });
      await page.keyboard.press("End");
      await page.keyboard.insertText(` ${word}!`);
      await expect.soft(line).toHaveText(`${word} ${word}!`);
    }
    await expectSaved(page);
    const { drafts } = await client.call("drafts", {});
    const { body } = await client.call("draft", { params: { id: drafts[0]!.id } });
    expect(body).toBe([...shown, ...WORDS.map((word) => `${word} ${word}!`)].join("\n\n"));
  });
}
