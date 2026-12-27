// Embedded photos must work with connect-src self, without fetching a data URL.
import { it, expect, vi, afterEach } from "vitest";
import { readScene, storeScene } from "./scene.ts";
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
