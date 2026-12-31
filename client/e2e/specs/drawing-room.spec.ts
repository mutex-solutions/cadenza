// A drawing in a note has its room before its picture comes, so what is under it stays under the pointer.
import { createClient, uploadFiles } from "@cadenza/app-transport";
import type { Page } from "@playwright/test";
import { makeCanvas } from "../src/canvas.ts";
import { expect, test, type Cadenza } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

const box = (id: string, width: number, height: number) => ({ id, type: "rectangle", x: 0, y: 0, width, height });

/** A note with one drawing and the picture the editor keeps beside it: 24 px around the shapes, at most 2560 px on the longer side. */
async function noteWith(cadenza: Cadenza, name: string, width: number, height: number) {
  const client = createClient({ baseUrl: cadenza.server.url, token: () => cadenza.owner.token, showsAuthors: "always" });
  const id = await makeCanvas(client, "Trip", "Station");
  let version = 1;
  const save = async (shape: string) => {
    const scene = { type: "excalidraw", elements: [box(shape, width, height)] };
    const [file] = await uploadFiles(client, [
      { name: "map.excalidraw", type: "application/octet-stream", data: new Blob([JSON.stringify(scene)]) },
    ]);
    const scale = Math.min(1, 2560 / (Math.max(width, height) + 48));
    const size = { width: Math.floor((width + 48) * scale), height: Math.floor((height + 48) * scale) };
    const data = new Blob([new Uint8Array(greyPng(size.width, size.height))]);
    const [picture] = await uploadFiles(client, [{ name: `drawing-${file!.sha256}.png`, type: "image/png", data, ...size }]);
    const body = `The station.\n\n![${name}](map.excalidraw)\n\nMeet at the entrance.`;
    await client.call("note-save", { params: { id }, body: { base_version: version++, body, files: [file!, picture!] } });
    return file!.sha256;
  };
  return { id, save, sha: await save("first") };
}

/** Holds what the server says of a drawing's shapes until it is let go. */
async function hold(page: Page, answer: "gives" | "fails" = "gives") {
  let go!: () => void;
  const held = new Promise<void>((resolve) => (go = resolve));
  let asked = false;
  await page.route(/\/(blob|api\/v1\/files)\//, async (route) => {
    if (route.request().method() !== "GET") return route.fallback();
    asked = true;
    await held;
    await (answer === "fails" ? route.fulfill({ status: 404, body: "" }) : route.fallback());
  });
  return { go, asked: () => asked };
}

/** Where the button and the text under the drawing stood, frame by frame, from the first one that shows the note. */
async function watch(page: Page, fontSize: number) {
  await page.addInitScript((px) => {
    const seen: number[][] = [];
    Object.assign(window, { seen });
    const look = () => {
      document.documentElement?.style.setProperty("font-size", `${px}px`, "important");
      const text = document.querySelector(".post-summary");
      if (text) {
        const top = text.getBoundingClientRect().top;
        const under = [...text.querySelectorAll("button:not(.draw-waits *), p:last-of-type")];
        const now = under.map((el) => el.getBoundingClientRect().top - top);
        const last = seen.at(-1);
        // Firefox counts in sixtieths of a pixel: the same place can differ by one.
        if (now.length !== last?.length || now.some((at, i) => Math.abs(at - last[i]!) > 0.25)) seen.push(now);
      }
      requestAnimationFrame(look);
    };
    requestAnimationFrame(look);
  }, fontSize);
  return () => page.evaluate(() => (window as unknown as { seen: number[][] }).seen);
}

const drawn = (page: Page) =>
  expect.poll(() => page.locator(".post-summary img").evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBeGreaterThan(0);
const frames = (page: Page) =>
  page.evaluate(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));

for (const size of [16, 32])
  test(`the first paint leaves room for Edit while membership is unknown, text ${size} px`, async ({ page, cadenza }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const { id } = await noteWith(cadenza, "Map", 260, 130);
    const places = await watch(page, size);
    const picture = await hold(page);
    let release!: () => void;
    const membership = new Promise<void>((done) => (release = done));
    await page.route(/\/api\/v1\/(library\?|artifacts\/[^/]+\/sharing)/, async (route) => {
      await membership;
      await route.fallback();
    });
    await page.goto(`/a/${id}`);
    const edit = page.getByRole("button", { name: "Edit drawing: Map" });
    await expect(page.getByText("Meet at the entrance.")).toBeVisible();
    await frames(page);
    await expect(edit).toHaveCount(0);
    const first = (await places())[0];
    release();
    await expect(edit).toBeVisible();
    await frames(page);
    const seen = await places();
    picture.go();
    expect(seen).toEqual([first]);
  });

for (const width of [390, 1280]) {
  test(`a press on Edit drawing that the picture comes into opens the editor, ${width} px wide`, async ({ page, cadenza }) => {
    await page.setViewportSize({ width, height: 844 });
    const { id } = await noteWith(cadenza, "Map", 260, 130);
    const answer = await hold(page);
    await page.goto(`/a/${id}`);
    const edit = page.getByRole("button", { name: "Edit drawing: Map" });
    await expect(edit).toBeVisible();
    await edit.scrollIntoViewIfNeeded();
    await expect.poll(answer.asked).toBe(true);
    const before = (await edit.boundingBox())!;
    await page.mouse.move(before.x + before.width / 2, before.y + before.height / 2);
    await page.mouse.down();
    answer.go();
    await drawn(page);
    await frames(page);
    const after = await edit.boundingBox();
    await page.mouse.up();
    expect.soft(after).toEqual(before);
    await expect(page.locator(".draw-page")).toBeVisible();
  });

  // The capped pictures are wider than either column; the smallest drawing's name is longer than its picture is high.
  for (const [name, w, h] of [
    ["Map", 500, 1600],
    ["Capped tall", 1552, 3152],
    ["Capped wide", 3152, 1552],
    ["The way from the station to the entrance, past the bakery and over the bridge", 100, 40],
  ] as const)
    for (const text of [16, 32])
      for (const how of ["gives", "fails"] as const)
        test(`nothing moves under a drawing ${w} wide when its picture ${how === "gives" ? "comes" : "fails"}, ${width} px wide, text ${text} px`, async ({
          page,
          cadenza,
        }) => {
          await page.setViewportSize({ width, height: 844 });
          const { id } = await noteWith(cadenza, name, w, h);
          const places = await watch(page, text);
          const answer = await hold(page, how);
          await page.goto(`/a/${id}`);
          await expect(page.getByRole("button", { name: `Edit drawing: ${name}` })).toBeVisible();
          await expect.poll(answer.asked).toBe(true);
          await page.evaluate(() => document.fonts.ready.then(() => true));
          await frames(page);
          const settled = (await places()).at(-1);
          const room = await page
            .locator(".post-summary img")
            .evaluate((i) => [i.clientWidth, i.parentElement!.clientWidth, i.clientHeight]);
          const shown = Math.min(w + 48, room[1]!);
          expect(room[0]).toBe(shown);
          expect(Math.abs(room[2]! - (shown * (h + 48)) / (w + 48)), "the drawing's own height is kept").toBeLessThanOrEqual(1);
          const gone = page.waitForResponse((r) => /\/(blob|api\/v1\/files)\//.test(r.url()));
          answer.go();
          await gone;
          if (how === "gives") await drawn(page);
          await frames(page);
          expect((await places()).at(-1), "with the picture, or without it").toEqual(settled);
          expect(await places(), "from the first frame on").toEqual([settled]);
        });
}

test("a newer drawing of the same size takes the place of the old one, and nothing moves", async ({ page, cadenza }) => {
  const { id, save, sha } = await noteWith(cadenza, "Map", 260, 130);
  const places = await watch(page, 16);
  await page.goto(`/a/${id}`);
  await drawn(page);
  const file = () => page.locator(".post-summary img").getAttribute("data-file");
  expect(await file()).toContain(sha);
  const next = await save("second");
  await expect.poll(file, { timeout: 15_000 }).toContain(next);
  await drawn(page);
  await frames(page);
  expect(await places()).toHaveLength(1);
});

test("a capped picture narrower than the column does not shrink the drawing", async ({ page, cadenza }) => {
  await page.setViewportSize({ width: 1280, height: 844 });
  const { id } = await noteWith(cadenza, "Map", 500, 2600);
  const answer = await hold(page);
  await page.goto(`/a/${id}`);
  await expect.poll(answer.asked).toBe(true);
  const img = page.locator(".post-summary img");
  await expect(img).not.toHaveAttribute("height");
  answer.go();
  await drawn(page);
  expect(await img.evaluate((i) => [i.clientWidth, i.clientHeight])).toEqual([548, 2648]);
});
