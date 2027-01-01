// The phone sees only the viewer's global entry, not the web app's imports.
import { afterEach, expect, it, vi } from "vitest";
import type { drawing } from "./drawing.ts";
import "./iife.ts";

const api = (window as unknown as { CadenzaViewer: { drawing?: typeof drawing; writtenNumbers?: boolean } }).CadenzaViewer;
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("offers the WebView one cleaned dark blob for reading and zoom", async () => {
  const file = { sha256: "png", name: "map.png", size: 1, type: "image/png" };
  const source = { ...file, sha256: "json", drawing: { png: "png", svg: "light", svg_dark: "dark", shapes: 2 } };
  const post = {
    id: "p",
    seq: 1,
    title: "Map",
    created_at: 1,
    attachments: [
      { index: 1, file },
      { index: 2, file: source },
    ],
  };
  const resolve = vi.fn(async (hash: string) => hash);
  vi.stubGlobal(
    "fetch",
    async () => new Response('<svg xmlns="http://www.w3.org/2000/svg"><image href="https://outside.test/a"/><text>Hà Nội</text></svg>'),
  );
  const blob = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:picture");
  const revoke = vi.spyOn(URL, "revokeObjectURL");
  const picture = api.drawing?.(post, true, resolve);
  expect(picture?.attachments.map((a) => a.index)).toEqual([1]);
  expect(await picture!.resolveFile("png")).toBe("blob:picture");
  expect(await picture!.resolveFile("png")).toBe("blob:picture");
  expect(resolve.mock.calls).toEqual([["dark"]]);
  const bytes = await (blob.mock.calls[0]![0] as Blob).text();
  expect(bytes).toContain("Hà Nội");
  expect(bytes).not.toContain("outside.test");
  picture!.close();
  expect(revoke).toHaveBeenCalledWith("blob:picture");
});

it("tells the phone that it draws numbers as they were written", () => {
  expect(api.writtenNumbers).toBe(true);
});
