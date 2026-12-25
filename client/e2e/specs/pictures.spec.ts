import { crc32 } from "node:zlib";
import { test, expect } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";

/** A PNG 60 wide and 20 high whose EXIF says to show it turned by 90 degrees, as tools that convert a phone photo write it. */
function turnedPng(): Buffer {
  const raw = greyPng(60, 20);
  const exif = Buffer.from([0x4d, 0x4d, 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0]);
  const body = Buffer.concat([Buffer.from("eXIf", "latin1"), exif]);
  const size = Buffer.alloc(4);
  size.writeUInt32BE(exif.length);
  const sum = Buffer.alloc(4);
  sum.writeUInt32BE(crc32(body));
  const afterHead = 33; // signature and IHDR
  return Buffer.concat([raw.subarray(0, afterHead), size, body, sum, raw.subarray(afterHead)]);
}

for (const keep_sharp of [false, true]) {
  test(`a turned PNG is shown upright when pictures are ${keep_sharp ? "kept sharp" : "made smaller"}`, async ({ app, page, cadenza }) => {
    const { client } = cadenza.owner;
    await client.call("pictures-set", { body: { keep_sharp } });
    try {
      await page.setContent(`<img src="data:image/png;base64,${turnedPng().toString("base64")}">`);
      const shown = () =>
        page
          .locator("img")
          .last()
          .evaluate((i: HTMLImageElement) => [i.naturalWidth, i.naturalHeight]);
      await expect.poll(shown).toEqual([20, 60]); // what the browser shows before the upload
      await app.gotoLibrary();
      await app.add("New canvas");
      await page.getByRole("textbox").first().fill("Turned picture");
      await page.getByLabel("Attach files").setInputFiles({ name: "turned.png", mimeType: "image/png", buffer: turnedPng() });
      await expect(page.getByRole("button", { name: "Remove" })).toBeVisible();
      await page.getByRole("button", { name: "Publish" }).click();
      const picture = page.getByRole("main").getByRole("img", { name: /turned/ });
      await expect.poll(() => picture.evaluate((i: HTMLImageElement) => [i.naturalWidth, i.naturalHeight])).toEqual([20, 60]);
    } finally {
      await client.call("pictures-set", { body: { keep_sharp: false } });
    }
  });
}

test("the arrow keys change the picture choice and back again", async ({ app, page }) => {
  await app.settings("pictures");
  const choices = page.getByRole("radiogroup", { name: "Pictures" });
  await choices.getByRole("radio", { name: "Smaller files" }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(app.toast("New PNG pictures stay sharp")).toBeVisible();
  await expect(choices.getByRole("radio", { name: "Keep sharp" })).toBeFocused();
  await page.keyboard.press("ArrowLeft");
  await expect(app.toast("New pictures are made smaller")).toBeVisible();
  await expect(choices.getByRole("radio", { name: "Smaller files" })).toBeFocused();
});
