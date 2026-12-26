import { afterEach, describe, expect, it, vi } from "vitest";
import { file } from "../test/pictures.ts";
import { canCopy, canHandOver, copyPicture, fileOf, handOver, save, seeThrough } from "./media-files.ts";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const png = file("a.png");

describe("fileOf", () => {
  it("asks past the browser's cache when what lies there can't be read", async () => {
    const get = vi.fn().mockRejectedValueOnce(new TypeError("CORS")).mockResolvedValue(new Response("bytes"));
    vi.stubGlobal("fetch", get);
    const f = await fileOf("https://files.test/a", png);
    expect([f.name, f.type, f.size]).toEqual(["a.png", "image/png", 5]);
    expect(get.mock.calls.map((c) => (c[1] as RequestInit).cache)).toEqual(["default", "reload"]);
  });

  it("fails when the file is gone", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("", { status: 404 })),
    );
    await expect(fileOf("https://files.test/a", png)).rejects.toThrow("404");
  });
});

describe("handing over", () => {
  const nav = (over: object) => over as unknown as Navigator;

  it("is there only where the browser takes this file", () => {
    expect(canHandOver(nav({}), png)).toBe(false);
    expect(canHandOver(nav({ canShare: () => false }), png)).toBe(false);
    expect(canHandOver(nav({ canShare: () => true }), png)).toBe(true);
    expect(canHandOver(nav({ canShare: () => true }), { ...png, size: 60 * 1024 * 1024 })).toBe(false);
    expect(
      canHandOver(
        nav({
          canShare: () => {
            throw new Error();
          },
        }),
        png,
      ),
    ).toBe(false);
  });

  it("takes a closed sheet as done, and tells other failures", async () => {
    const bytes = new File(["x"], "a.png");
    const fails = (name: string) => nav({ share: () => Promise.reject(Object.assign(new Error(name), { name })) });
    expect(await handOver(fails("AbortError"), bytes)).toBe("done");
    expect(await handOver(fails("NotAllowedError"), bytes)).toBe("again");
    await expect(handOver(fails("DataError"), bytes)).rejects.toThrow("DataError");
  });
});

describe("copying", () => {
  it("is for pictures, and gives the clipboard a PNG", async () => {
    let item: Record<string, Promise<Blob>> = {};
    vi.stubGlobal(
      "ClipboardItem",
      class {
        constructor(what: Record<string, Promise<Blob>>) {
          item = what;
        }
      },
    );
    vi.spyOn(navigator.clipboard, "write").mockResolvedValue(undefined);
    expect([canCopy(navigator, png), canCopy(navigator, file("a.mp4", "video/mp4"))]).toEqual([true, false]);
    const bytes = new File(["x"], "a.png", { type: "image/png" });
    await copyPicture(navigator, document, Promise.resolve(bytes));
    expect(await item["image/png"]).toBe(bytes);

    // Any other kind is drawn again as one.
    vi.stubGlobal("createImageBitmap", async () => ({ width: 3, height: 2 }));
    const drawn = new Blob(["png"], { type: "image/png" });
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
    vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation((done) => done(drawn));
    await copyPicture(navigator, document, Promise.resolve(new File(["x"], "a.webp", { type: "image/webp" })));
    expect(await item["image/png"]).toBe(drawn);
  });
});

describe("saving", () => {
  it("saves a picture's bytes, as its link would only open it, and a video by its link", async () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("bytes")),
    );
    vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:x");
    const gone = vi.spyOn(URL, "revokeObjectURL").mockReturnValue(undefined);
    const links: [string, string][] = [];
    vi.spyOn(HTMLElement.prototype, "click").mockImplementation(function (this: HTMLElement) {
      links.push([this.getAttribute("href") ?? "", this.getAttribute("download") ?? ""]);
    });
    await save(document, "https://files.test/a", png);
    await save(document, "https://files.test/v", file("v.mp4", "video/mp4"));
    expect(links).toEqual([
      ["blob:x", "a.png"],
      ["https://files.test/v", "v.mp4"],
    ]);
    expect(fetch).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(60_000);
    expect(gone).toHaveBeenCalledWith("blob:x");
    vi.useRealTimers();
  });
});

describe("seeThrough", () => {
  const canvas = (alpha: number | Error) =>
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
      drawImage: () => undefined,
      getImageData: () => {
        if (alpha instanceof Error) throw alpha;
        return { data: [1, 2, 3, 255, 1, 2, 3, alpha] };
      },
    } as never);
  const img = {} as HTMLImageElement;

  it("looks at PNG and WebP, and says yes when it may not look", () => {
    canvas(255);
    expect(seeThrough(document, img, "image/png")).toBe(false);
    canvas(0);
    expect(seeThrough(document, img, "image/webp")).toBe(true);
    expect(seeThrough(document, img, "image/jpeg")).toBe(false);
    canvas(new Error("tainted"));
    expect(seeThrough(document, img, "image/png")).toBe(true);
  });
});
