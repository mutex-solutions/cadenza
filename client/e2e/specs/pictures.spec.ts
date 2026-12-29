import { crc32 } from "node:zlib";
import { canvasText, writeCanvas } from "../src/canvas.ts";
import { test, expect } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";
import { sessions } from "../src/scenario.ts";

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
  test(`a turned PNG is shown upright when pictures are ${keep_sharp ? "kept sharp" : "made smaller"}`, async ({
    app,
    page,
    cadenza,
    browserName,
  }) => {
    const { client } = cadenza.owner;
    await client.call("pictures-set", { body: { keep_sharp } });
    try {
      await page.setContent(`<img src="data:image/png;base64,${turnedPng().toString("base64")}">`);
      const shown = () =>
        page
          .locator("img")
          .last()
          .evaluate((i: HTMLImageElement) => [i.naturalWidth, i.naturalHeight]);
      // What the browser shows before the upload. WebKit on Linux doesn't turn a PNG by its EXIF: it lies, before and after.
      const upright = browserName === "webkit" ? [60, 20] : [20, 60];
      await expect.poll(shown).toEqual(upright);
      await app.gotoLibrary();
      await app.add("New note");
      await writeCanvas(page, "Turned picture\n");
      await page.getByLabel("Choose pictures").setInputFiles({ name: "turned.png", mimeType: "image/png", buffer: turnedPng() });
      // The editor puts empty images of its own beside a picture, for the caret.
      const picture = canvasText(page).locator("img:not(.cm-widgetBuffer)");
      await expect(picture).toHaveCount(1);
      await expect.poll(() => picture.evaluate((i: HTMLImageElement) => [i.naturalWidth, i.naturalHeight])).toEqual(upright);
    } finally {
      await client.call("pictures-set", { body: { keep_sharp: false } });
    }
  });
}

test("the arrow keys change the picture choice and back again", async ({ app, page }) => {
  await app.settings("pictures");
  const choices = page.getByRole("radiogroup", { name: "Pictures" });
  await choices.getByRole("radio", { name: "Smaller" }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(app.toast("New PNG pictures stay sharp")).toBeVisible();
  await expect(choices.getByRole("radio", { name: "Sharper" })).toBeFocused();
  await page.keyboard.press("ArrowLeft");
  await expect(app.toast("New pictures are made smaller")).toBeVisible();
  await expect(choices.getByRole("radio", { name: "Smaller" })).toBeFocused();
});

for (const width of ["normal", "full"])
  test(`text stays where it is when pictures come, and small ones aren't blown up (${width})`, async ({ app, page }) => {
    const m = app.agentMachine("s1");
    const s = sessions.s1;
    for (const [name, png] of [
      ["wide.png", greyPng(1000, 500)],
      ["small.png", greyPng(60, 40)],
    ] as const)
      await m.file(s, name, png);
    const f = (n: string) => ({ file: `./${n}` });
    const data = {
      image: f("wide.png"),
      compare: { before: f("wide.png"), after: f("wide.png") },
      gallery: [f("small.png"), f("wide.png")],
      text: "Below",
    };
    const template = {
      name: `place-${width}`,
      use_for: "Pictures with text below.",
      guide: "For checking that nothing moves.",
      slots: Object.keys(data).map((name) => ({ name, block: name, label: name, ...(name === "text" ? { required: true } : {}) })),
      example: data,
    };
    await m.json(s, ["add-template", await m.file(s, "place.json", JSON.stringify(template))]);
    const post = ["post", "--new", "--title", "Place", "--template", template.name, "--data", JSON.stringify(data)];
    const { thread } = await m.json<{ thread: string }>(s, post);

    let come = () => {};
    const held = new Promise<void>((done) => (come = done));
    await page.route("**/*", async (route) => {
      if (route.request().resourceType() === "image") await held;
      await route.fallback();
    });
    await page.goto(`/t/${thread}`);
    await page.evaluate((w) => localStorage.setItem("cadenza.width", w), width);
    await page.reload();
    const tops = () =>
      page
        .locator(".cz-slot")
        .evaluateAll((all) => all.map((e) => Math.round(e.getBoundingClientRect().top - all[0]!.getBoundingClientRect().top)));
    await expect.poll(async () => (await tops()).length).toBe(4);
    for (const slot of await page.locator(".cz-slot").all()) await slot.scrollIntoViewIfNeeded();
    const before = await tops();
    come();
    const drawn = () => page.locator(".cz-slot img").evaluateAll((all) => all.map((i) => (i as HTMLImageElement).naturalWidth));
    await expect.poll(drawn).toEqual([1000, 1000, 1000, 60, 1000]);
    expect(before[1]).toBeGreaterThan(250);
    expect(await tops()).toEqual(before);
    expect(
      await page
        .locator(".cz-gallery-item img")
        .first()
        .evaluate((i) => i.clientWidth),
    ).toBe(60);
  });
