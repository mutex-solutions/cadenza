// What a post says of a picture's size only keeps its place: once the picture is there, its own size counts.
import { uploadFiles } from "@cadenza/app-transport";
import { test, expect } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";
import { sessions } from "../src/scenario.ts";

test("a picture in a canvas's text is drawn in its own size, whatever the post says", async ({ page, cadenza }) => {
  const { client } = cadenza.owner;
  const data = new Blob([new Uint8Array(greyPng(60, 40))]);
  const files = await uploadFiles(client, [{ data, name: "small.png", type: "image/png", width: 1600, height: 800 }]);
  const draft = await client.call("draft-save", { body: { title: "Wrong size", body: "Before\n\n![Small](small.png)\n\nAfter", files } });
  const { artifact_id } = await client.call("draft-publish", { params: { id: draft.id } });
  await page.goto(`/a/${artifact_id}`);
  const picture = page.getByRole("button", { name: "Open picture: Small" });
  await expect.poll(() => picture.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(60);
  await expect.poll(() => picture.evaluate((i) => i.clientWidth)).toBe(60);
});

test("text under a picture narrower than the column stays where it is when the picture comes", async ({ page, cadenza }) => {
  const { client } = cadenza.owner;
  const data = new Blob([new Uint8Array(greyPng(400, 1400))]);
  const files = await uploadFiles(client, [{ data, name: "tall.png", type: "image/png", width: 400, height: 1400 }]);
  const { artifact_id } = await client.call("artifact-upload", { body: { title: "Tall", files } });
  let come = () => {};
  const held = new Promise<void>((done) => (come = done));
  await page.route("**/*", async (route) => {
    if (route.request().resourceType() === "image") await held;
    await route.fallback();
  });
  await page.goto(`/a/${artifact_id}`);
  const place = page.locator(".cz-image");
  const height = () => place.evaluate((e) => Math.round(e.getBoundingClientRect().height));
  await expect.poll(height).toBeGreaterThan(1300);
  const before = await height();
  come();
  await expect
    .poll(() => place.locator("img").evaluate((i: HTMLImageElement) => [i.complete && i.naturalWidth, i.getAttribute("width")]))
    .toEqual([400, null]);
  expect(await height()).toBe(before);
});

test("a comparison is as wide as the column on a phone-size screen, and both its pictures come", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const m = app.agentMachine("s1");
  const s = sessions.s1;
  await m.file(s, "before.png", greyPng(1000, 500));
  await m.file(s, "after.png", greyPng(1000, 500));
  const data = { compare: { before: { file: "./before.png" }, after: { file: "./after.png" } }, text: "Below" };
  const template = {
    name: "compare-narrow",
    use_for: "A comparison on a phone.",
    guide: "For checking its width.",
    slots: [
      { name: "compare", block: "compare", label: "Compare" },
      { name: "text", block: "text", label: "Text", required: true },
    ],
    example: data,
  };
  await m.json(s, ["add-template", await m.file(s, "compare-narrow.json", JSON.stringify(template))]);
  const post = ["post", "--new", "--title", "Narrow", "--template", template.name, "--data", JSON.stringify(data)];
  const { thread } = await m.json<{ thread: string }>(s, post);
  await page.goto(`/t/${thread}`);
  const pictures = page.locator(".cz-compare img");
  await expect(pictures).toHaveCount(2);
  await page.locator(".cz-compare").scrollIntoViewIfNeeded();
  await expect.poll(() => pictures.evaluateAll((all) => all.map((i) => (i as HTMLImageElement).naturalWidth))).toEqual([1000, 1000]);
  const column = await page.locator(".cz-compare").evaluate((e) => e.clientWidth);
  expect(await pictures.evaluateAll((all) => all.map((i) => i.clientWidth))).toEqual([column, column]);
});
