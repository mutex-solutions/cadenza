// Embedded photos must work with connect-src self, without fetching a data URL.
import { it, expect, vi, afterEach } from "vitest";
import { readScene, sceneFile, storeScene } from "./scene.ts";
afterEach(() => vi.unstubAllGlobals());
it("uploads an inline photo as a picture without a data URL request", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      throw Error("connect-src self");
    }),
  );
  const doc = { type: "excalidraw", elements: [{ type: "image", fileId: "a" }], files: { a: { dataURL: "data:image/png;base64,YQ==" } } };
  const scene = await readScene(new File([JSON.stringify(doc)], "photo.excalidraw"), async () => "");
  const sent: File[] = [];
  await storeScene(scene, async (files) => {
    sent.push(...files);
    return [{ name: "photo", type: "image/png", size: 1, sha256: "hash" }];
  });
  expect(await sent[0]!.text()).toBe("a");
  expect(await sent[1]!.text()).toContain("file:hash");
  expect(fetch).not.toHaveBeenCalled();
});
it("opens the matching photo in a stored drawing", async () => {
  const photo = { name: "map.png", type: "image/png", size: 1, sha256: "photo" };
  const doc = { type: "excalidraw", elements: [{ type: "image", fileId: "a" }], files: { a: { dataURL: "file:photo" } } };
  vi.stubGlobal("fetch", async (url: string) => new Response(url === "drawing" ? JSON.stringify(doc) : "a"));
  const scene = await readScene(
    { name: "map.excalidraw", type: "application/octet-stream", size: 100, sha256: "drawing", drawing: { shapes: 1, inside: [photo] } },
    async (hash) => hash,
  );
  expect(scene.files.a?.dataURL).toBe("data:image/png;base64,YQ==");
});

it("explains why a file containing an embedded page cannot be added", async () => {
  await expect(
    readScene(new File([JSON.stringify({ type: "excalidraw", elements: [{ type: "embeddable" }] })], "plan.excalidraw"), async () => ""),
  ).rejects.toThrow(/web page embedded/);
});

it.each(["{", "{}"])("explains how to recover from a damaged drawing: %s", async (text) => {
  const { importDrawing } = await import("./importDrawing.ts");
  await expect(importDrawing(new File([text], "map.excalidraw"), vi.fn())).rejects.toThrow(
    "Couldn't read this drawing. Choose another file or turn off “Add as a drawing you can edit”.",
  );
});

const file = (elements: unknown[], files?: object) => new File([JSON.stringify({ type: "excalidraw", elements, files })], "map.excalidraw");
const boxes = (n: number, more = {}) => Array.from({ length: n }, (_, i) => ({ id: `s${i}`, type: "ellipse", ...more }));
const photos = (n: number) => Object.fromEntries(Array.from({ length: n }, (_, i) => [i, { dataURL: "data:image/png;base64,YQ==" }]));

it("reads a stored drawing with a line without points, also a deleted one", async () => {
  const scene = await readScene(
    file([
      { id: "a", type: "ellipse" },
      { id: "l1", type: "line" },
      { id: "l2", type: "arrow", isDeleted: true },
    ]),
    async () => "",
  );
  expect(scene.elements.map((e) => e.id)).toEqual(["a", "l1"]);
  expect(scene.elements[1]).toHaveProperty("points.length", 2);
});

it.each([
  ["shapes", () => file(boxes(5001)), "This drawing has 5,001 shapes. It can have up to 5,000."],
  ["pictures", () => file([], photos(21)), "This drawing has 21 pictures. It can have up to 20."],
])("says how many %s an uploaded drawing has and may have", async (_, source, words) => {
  const { importDrawing } = await import("./importDrawing.ts");
  const send = vi.fn();
  await expect(importDrawing(source(), send)).rejects.toThrow(words);
  expect(send).not.toHaveBeenCalled();
});

it("counts only the shapes that are left", async () => {
  const scene = await readScene(file([...boxes(5000), ...boxes(50, { isDeleted: true })]), async () => "");
  expect(scene.elements).toHaveLength(5000);
});

// The editor writes about 600 bytes a shape: 5,000 of them are over the server's 2 MB.
const full = {
  x: 1200.5,
  y: 300.25,
  width: 160,
  height: 80,
  angle: 0,
  strokeColor: "#1e1e1e",
  backgroundColor: "transparent",
  fillStyle: "solid",
  strokeWidth: 2,
  strokeStyle: "solid",
  roughness: 1,
  opacity: 100,
  groupIds: [],
  frameId: null,
  index: "b0A",
  roundness: null,
  seed: 1234567,
  version: 141,
  versionNonce: 2026268373,
  isDeleted: false,
  boundElements: [],
  updated: 1766800000000,
  link: null,
  locked: false,
};
it("fits 5,000 shapes as the editor writes them into 2 MB", async () => {
  const scene = { elements: boxes(5000, full) as never, files: {} };
  expect(JSON.stringify(scene).length).toBeGreaterThan(2 * 1024 * 1024);
  const kept = sceneFile(scene);
  expect(kept.size).toBeLessThan(2 * 1024 * 1024);
  const back = await readScene(kept, async () => "");
  expect(back.elements).toHaveLength(5000);
  expect(back.elements[0]).toMatchObject({ id: "s0", x: 1200.5, seed: 1234567, version: 141 });
  // A smaller one is written as before.
  expect(await sceneFile({ elements: boxes(1, full) as never, files: {} }).text()).toContain('"versionNonce":2026268373');
});

it("says the size and the limit of a drawing that is too large, before anything is sent", async () => {
  const send = vi.fn();
  const scene = { elements: [{ id: "a", type: "text", text: "x".repeat(2.4 * 1024 * 1024) }] as never, files: {} };
  await expect(storeScene(scene, send)).rejects.toThrow("This drawing is 2.5 MB. It can have up to 2 MB.");
  await expect(storeScene({ elements: boxes(5001) as never, files: {} }, send)).rejects.toThrow("5,001 shapes");
  expect(send).not.toHaveBeenCalled();
});
