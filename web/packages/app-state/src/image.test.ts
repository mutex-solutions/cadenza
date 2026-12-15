import { describe, expect, it, vi } from "vitest";
import { browserImageConverter, fitWithin, withExtension } from "./image.ts";

describe("image", () => {
  it("fits sizes without scaling up", () => {
    expect(fitWithin(5120, 2560, 2560)).toEqual({ width: 2560, height: 1280 });
    expect(fitWithin(100, 50, 640)).toEqual({ width: 100, height: 50 });
    expect(fitWithin(1000, 4000, 640)).toEqual({ width: 160, height: 640 });
  });
  it("swaps extensions", () => {
    expect(withExtension("IMG_1.HEIC", "webp")).toBe("IMG_1.webp");
    expect(withExtension("noext", "webp")).toBe("noext.webp");
    expect(withExtension(".jpg", "webp")).toBe("photo.webp");
  });
  it("browser converter makes a 2560 px image and a 640 px preview at quality 0.8", async () => {
    const close = vi.fn();
    const encode = vi.fn(async (_s: unknown, w: number, h: number, type: string) => new Blob([`${w}x${h}`], { type }));
    const conv = browserImageConverter({ decode: async () => ({ width: 4000, height: 3000, close }), encode });
    const out = await conv.toWebP(new Blob(["jpeg"]));
    expect(out.type).toBe("image/webp");
    expect([out.width, out.height]).toEqual([2560, 1920]);
    expect(await out.full.text()).toBe("2560x1920");
    expect(await out.preview.text()).toBe("640x480");
    expect(encode.mock.calls[0]!.slice(1)).toEqual([2560, 1920, "image/webp", 0.8]);
    expect(close).toHaveBeenCalled();
  });
  it("makes JPEG instead when the browser can't make WebP (it returns PNG)", async () => {
    // Like older Safari: asked for WebP, it encodes PNG; JPEG works.
    const encode = vi.fn(
      async (_s: unknown, w: number, h: number, type: string, _q: number) =>
        new Blob([`${w}x${h}`], { type: type === "image/webp" ? "image/png" : type }),
    );
    const conv = browserImageConverter({ decode: async () => ({ width: 4000, height: 3000 }), encode });
    const out = await conv.toWebP(new Blob(["x"]));
    expect(out.type).toBe("image/jpeg");
    expect(out.full.type).toBe("image/jpeg");
    expect(out.preview.type).toBe("image/jpeg");
    expect(await out.preview.text()).toBe("640x480");
    expect(encode.mock.calls.map((c) => c[3])).toEqual(["image/webp", "image/jpeg", "image/jpeg"]);
    expect(encode.mock.calls[1]![4]).toBe(0.85);
  });
});
