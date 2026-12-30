import { afterEach, expect, it, vi } from "vitest";
import { renderPost, setLazyLoaders } from "./core.ts";
import { drawing } from "./drawing.ts";
import { flush, installIO, options } from "./test/setup.ts";
import type { MediaHost } from "./types.ts";

const never = () => new Promise<never>(() => undefined);

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const file = { sha256: "png", name: "map.png", size: 1, type: "image/png", width: 536, height: 386 };
const post = {
  id: "p",
  seq: 1,
  title: "Map",
  created_at: 1,
  attachments: [
    { index: 0, file },
    {
      index: 1,
      file: { ...file, sha256: "json", drawing: { png: "png", svg: "light", svg_dark: "dark", shapes: 2, box: [-24, -24, 268.4, 193] } },
    },
  ],
};
const saved =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 268.4 193" filter="invert(93%) hue-rotate(180deg)"><defs/>' +
  '<rect x="0" y="0" width="268.4" height="193" fill="#ffffff"/><g><rect width="20" height="10" fill="#ffffff"/></g></svg>';

async function shown(dark: boolean, paper?: string) {
  vi.stubGlobal("fetch", async () => new Response(saved));
  const blob = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:picture");
  await drawing(post, dark, async (hash) => hash, undefined, paper)!.resolveFile("png");
  return (blob.mock.calls[0]![0] as Blob).text();
}

it("puts a dark drawing on the theme's paper, and nothing else in it", async () => {
  const svg = await shown(true, "#dcd6ca");
  expect(svg.match(/fill="#dcd6ca"/g)).toHaveLength(1);
  expect(svg).toMatch(/width="268.4" height="193" fill="#dcd6ca"/);
  expect(svg).toMatch(/width="20" height="10" fill="#ffffff"/);
});

it("leaves the paper white in light, and where the host names none", async () => {
  expect(await shown(false, "#dcd6ca")).not.toContain("#dcd6ca");
  vi.restoreAllMocks();
  expect(await shown(true)).toMatch(/width="268.4" height="193" fill="#ffffff"/);
});

it("keeps the place of the drawing's own size, not of its sharper copy", () => {
  const [picture] = drawing(post, false, async (hash) => hash)!.attachments;
  expect(picture!.file).toMatchObject({ width: 268, height: 193 });
});

it("draws the scene, not a picture that is named like one", () => {
  const picture = { index: 0, file: { ...file, sha256: "p", name: "flow.excalidraw" } };
  const scene = { index: 1, file: { ...file, sha256: "j", name: "flow.excalidraw", type: "application/octet-stream" } };
  const drawn = (attachments: (typeof picture)[]) =>
    drawing(
      { ...post, attachments },
      false,
      async (hash) => hash,
      async () => saved,
    )?.attachments.map((a) => a.file?.name);
  expect(drawn([picture])).toBeUndefined();
  expect(drawn([picture, scene])).toEqual(["flow.excalidraw", "Map · version 1"]);
});

it("says a drawing's words and what is joined in it, from the file of its shapes", async () => {
  installIO();
  const elements = [
    { id: "a", type: "text", text: "Checkout" },
    { id: "b", type: "text", text: "Payment" },
    { id: "c", type: "arrow", startBinding: { elementId: "a" }, endBinding: { elementId: "b" }, endArrowhead: "arrow" },
  ];
  const asked: string[] = [];
  vi.stubGlobal("fetch", async (hash: string) => {
    asked.push(hash);
    return new Response(hash === "json" ? JSON.stringify({ elements }) : saved);
  });
  vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:picture");
  const shown = async (size: number, media?: MediaHost) => {
    const [picture, scene] = post.attachments;
    const attachments = [picture!, { ...scene!, file: { ...scene!.file, name: "map.excalidraw", type: "application/json", size } }];
    const drawn = drawing({ ...post, summary: "Checkout Payment", attachments }, false, async (hash) => hash)!;
    const box = document.createElement("div");
    renderPost(box, drawn.attachments, options({ resolveFile: drawn.resolveFile, ...(media ? { media } : {}) }));
    await vi.waitFor(() => expect(box.querySelector("img")!.getAttribute("src")).toBe("blob:picture"));
    await flush();
    return box.querySelector("img")!;
  };
  const words = "Checkout Payment. Joined: Checkout to Payment";
  setLazyLoaders({ chart: never, diagram: never, media: never });
  expect((await shown(900, {})).getAttribute("aria-label")).toBe(`Open picture: ${words}`);
  expect((await shown(900)).alt).toBe(words);
  // A large file isn't loaded for this, and one that can't be loaded changes nothing.
  asked.length = 0;
  expect((await shown(600 * 1024)).alt).toBe("Checkout Payment");
  expect(asked).toEqual(["light"]);
});
