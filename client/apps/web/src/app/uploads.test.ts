import { describe, expect, it, vi } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { pngBytes, pngChunk } from "@cadenza/app-state/test/png";
import { fakeConverter, fakeFetch } from "./test/helpers.tsx";
import { storedType, toUploadItems } from "./uploads.ts";

/** A server that keeps this account's choice, or one from before it. */
const account = (keep_sharp?: boolean) =>
  createClient({ fetch: fakeFetch(keep_sharp === undefined ? {} : { "GET /api/v1/pictures": () => ({ body: { keep_sharp } }) }).fetch });

describe("toUploadItems", () => {
  it("converts photos to WebP with a preview and keeps other allowed files", async () => {
    const items = await toUploadItems(
      [
        new File(["j"], "IMG_1.HEIC", { type: "image/heic" }),
        new File(["p"], "spec.pdf", { type: "application/pdf" }),
        new File(["z"], "logs.zip", { type: "application/zip" }),
      ],
      fakeConverter,
      account(true),
    );
    expect(items.map((i) => [i.name, i.type, !!i.preview])).toEqual([
      ["IMG_1.webp", "image/webp", true],
      ["spec.pdf", "application/pdf", false],
      ["logs.zip", "application/octet-stream", false],
    ]);
  });
  it("sends JPEG with a preview when the browser can't make WebP", async () => {
    const jpeg = { toWebP: vi.fn(async (b: Blob) => ({ full: b, preview: b, type: "image/jpeg", width: 1, height: 1 })) };
    const items = await toUploadItems([new File(["x"], "IMG_2.HEIC", { type: "image/heic" })], jpeg, account());
    expect(items.map((i) => [i.name, i.type, !!i.preview])).toEqual([["IMG_2.jpg", "image/jpeg", true]]);
  });
  it("sends the original photo as an image when conversion fails", async () => {
    const broken = { toWebP: vi.fn(async () => Promise.reject(new Error("decode"))) };
    expect((await toUploadItems([new File(["x"], "b.jpg", { type: "image/jpeg" })], broken, account()))[0]!.type).toBe("image/jpeg");
    expect((await toUploadItems([new File(["x"], "d.heic", { type: "image/heic" })], broken, account()))[0]!.type).toBe(
      "application/octet-stream",
    );
  });
});

describe("PNG pictures", () => {
  const noted = () =>
    new File([pngBytes(pngChunk("IHDR"), pngChunk("tEXt", "Secret"), pngChunk("IDAT", "px"), pngChunk("IEND"))], "Shot.PNG", {
      type: "image/png",
    });

  it("keep their pixels, without their notes, when the account keeps them sharp", async () => {
    const [item] = await toUploadItems([noted()], fakeConverter, account(true));
    expect([item!.name, item!.type, item!.preview?.type]).toEqual(["Shot.png", "image/png", "image/webp"]);
    const text = await item!.data.text();
    expect(text).toContain("IDATpx");
    expect(text).not.toContain("Secret");
  });

  it.each([
    ["wants smaller files", false],
    ["is on a server from before the choice", undefined],
  ])("become WebP when the account %s", async (_who, keep) => {
    const [item] = await toUploadItems([noted()], fakeConverter, account(keep));
    expect([item!.name, item!.type]).toEqual(["Shot.webp", "image/webp"]);
  });

  it("stay PNG where the browser can't make WebP, as Safari: a drawing's picture may not be a JPEG", async () => {
    const jpeg = {
      toWebP: async (b: Blob) => ({ full: b, preview: new Blob(["p"], { type: "image/jpeg" }), type: "image/jpeg", width: 1, height: 1 }),
    };
    const [item] = await toUploadItems([noted()], jpeg, account(false));
    expect([item!.name, item!.type, item!.preview?.type]).toEqual(["Shot.png", "image/png", "image/jpeg"]);
    expect(await item!.data.text()).not.toContain("Secret");
  });

  it.each(["", "application/octet-stream"])("are pictures too when the browser calls them %j", async (type) => {
    const file = new File([noted()], "Shot.PNG", { type });
    const [sharp] = await toUploadItems([file], fakeConverter, account(true));
    expect([sharp!.name, sharp!.type, sharp!.preview?.type]).toEqual(["Shot.png", "image/png", "image/webp"]);
    expect(await sharp!.data.text()).not.toContain("Secret");
    expect((await toUploadItems([file], fakeConverter, account(false)))[0]!.type).toBe("image/webp");
  });

  it("never go up with their notes: one that can't be made smaller is cleaned, a damaged one refused", async () => {
    const broken = { toWebP: () => Promise.reject(new Error("decode")) };
    const [whole] = await toUploadItems([noted()], broken, account(false));
    expect(whole!.type).toBe("image/png");
    expect(await whole!.data.text()).not.toContain("Secret");
    const cut = new File([noted().slice(0, 40)], "cut.png", { type: "image/png" });
    const headless = new File([pngBytes(pngChunk("IEND"))], "headless.png", { type: "image/png" });
    for (const file of [cut, headless])
      for (const keep of [true, false])
        await expect(toUploadItems([file], broken, account(keep))).rejects.toThrow(
          `${file.name} couldn't be read as an image, so it wasn't uploaded.`,
        );
  });

  it("become WebP when they can't be kept, and stay without notes when no preview can be made", async () => {
    const [bad] = await toUploadItems([new File(["not a png"], "a.png", { type: "image/png" })], fakeConverter, account(true));
    expect(bad!.type).toBe("image/webp");
    const broken = { toWebP: () => Promise.reject(new Error("decode")) };
    const [plain] = await toUploadItems([noted()], broken, account(true));
    expect([plain!.type, plain!.preview]).toEqual(["image/png", undefined]);
    expect(await plain!.data.text()).not.toContain("Secret");
  });
});

describe("storedType", () => {
  it("sends a web page as text/html, so it opens sandboxed, and a CSV as a plain file", () => {
    expect(storedType(new File(["<p>"], "page.html", { type: "text/html" }))).toBe("text/html");
    expect(storedType(new File(["<p>"], "Page.HTM", { type: "" }))).toBe("text/html");
    expect(storedType(new File(["a,b"], "refunds.csv", { type: "text/csv" }))).toBe("application/octet-stream");
  });
});

describe("a picture's size", () => {
  it("goes up with it: of what is stored, made smaller or kept sharp", async () => {
    const head = pngChunk("IHDR", [0, 0, 1, 44, 0, 0, 0, 200, 8, 6, 0, 0, 0]);
    const png = new File([pngBytes(head, pngChunk("IDAT", "px"), pngChunk("IEND"))], "a.png", { type: "image/png" });
    const size = async (keep: boolean) => {
      const [item] = await toUploadItems([png], fakeConverter, account(keep));
      return [item!.width, item!.height];
    };
    expect(await size(true)).toEqual([300, 200]);
    expect(await size(false)).toEqual([100, 100]);
  });
});
