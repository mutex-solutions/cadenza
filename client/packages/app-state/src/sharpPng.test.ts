import { describe, expect, it } from "vitest";
import { MAX_PICTURE_BYTES } from "./pictures.ts";
import { pngSize, sharpPng as sharp } from "./sharpPng.ts";
import { pngBytes, pngChunk as c } from "./test/png.ts";

const bytes = async (b: Blob | null) => (b ? [...new Uint8Array(await b.arrayBuffer())] : null);

const sharpPng = async (file: Blob) => {
  const out = sharp(new Uint8Array(await file.arrayBuffer()));
  return out && new Blob([out]);
};

describe("sharpPng", () => {
  it("keeps the picture's own bytes and drops what else the file says", async () => {
    const noted = pngBytes(
      c("IHDR"),
      c("iCCP", "colours"),
      c("tEXt", "Author Secret"),
      c("eXIf", "GPS"),
      c("tIME", "now"),
      c("IDAT", "pixels"),
      c("prVt", "app data"),
      c("IEND"),
      c("IDAT", "cropped away"),
    );
    const out = await sharpPng(noted);
    expect(await bytes(out)).toEqual(await bytes(pngBytes(c("IHDR"), c("iCCP", "colours"), c("IDAT", "pixels"), c("IEND"))));
  });

  it.each([
    ["big", [0x4d, 0x4d, 0, 42, 0, 0, 0, 8, 0, 2, 0x88, 0x25, 0, 4, 0, 0, 0, 1, 1, 2, 3, 4, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0]],
    ["little", [0x49, 0x49, 42, 0, 8, 0, 0, 0, 2, 0, 0x25, 0x88, 4, 0, 1, 0, 0, 0, 1, 2, 3, 4, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0]],
  ])("keeps which way up the picture is, and nothing else its camera wrote (%s-endian)", async (_order, exif) => {
    const turn = [0x4d, 0x4d, 0, 42, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0];
    const out = await sharpPng(pngBytes(c("IHDR"), c("eXIf", exif), c("IDAT", "pixels"), c("IEND")));
    expect(await bytes(out)).toEqual(await bytes(pngBytes(c("IHDR"), c("eXIf", turn), c("IDAT", "pixels"), c("IEND"))));
  });

  it("drops EXIF that turns nothing or can't be read", async () => {
    const plain = await bytes(pngBytes(c("IHDR"), c("IDAT"), c("IEND")));
    const upright = [0x4d, 0x4d, 0, 42, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, 1, 0, 0];
    const farAway = [0x4d, 0x4d, 0, 42, 0xff, 0xff, 0xff, 0xff, 0, 1];
    for (const exif of [upright, upright.slice(0, 15), farAway, []])
      expect(await bytes(await sharpPng(pngBytes(c("IHDR"), c("eXIf", exif), c("IDAT"), c("IEND"))))).toEqual(plain);
  });

  it("keeps an animation", async () => {
    const moving = pngBytes(c("IHDR"), c("acTL"), c("fcTL"), c("IDAT"), c("fcTL"), c("fdAT", "2"), c("IEND"));
    expect(await bytes(await sharpPng(moving))).toEqual(await bytes(moving));
  });

  it("is nothing for another kind of file, one cut short, one without its header or one too big to store", async () => {
    expect(await sharpPng(new Blob(["\xff\xd8 a photo"], { type: "image/png" }))).toBeNull();
    expect(await sharpPng(pngBytes(c("IHDR"), c("IDAT", "pixels")))).toBeNull();
    const cut = pngBytes(c("IHDR"), c("IDAT", "pixels"));
    expect(await sharpPng(cut.slice(0, cut.size - 3))).toBeNull();
    expect(await sharpPng(pngBytes(c("IEND")))).toBeNull();
    expect(await sharpPng(pngBytes(c("IHDR", "short"), c("IDAT", "pixels"), c("IEND")))).toBeNull();
    expect(await sharpPng(pngBytes(c("IDAT", "pixels"), c("IHDR"), c("IEND")))).toBeNull();
    const huge = new Uint8Array(MAX_PICTURE_BYTES + 12);
    new DataView(huge.buffer).setUint32(0, MAX_PICTURE_BYTES);
    huge.set([73, 68, 65, 84], 4); // IDAT
    expect(await sharpPng(pngBytes(c("IHDR"), huge, c("IEND")))).toBeNull();
  });
});

describe("pngSize", () => {
  const head = c("IHDR", [0, 0, 1, 44, 0, 0, 0, 200, 8, 6, 0, 0, 0]);
  const turn = (n: number) => c("eXIf", [0x4d, 0x4d, 0, 42, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, n, 0, 0, 0, 0, 0, 0]);
  const size = async (...more: ReturnType<typeof c>[]) =>
    pngSize(new Uint8Array(await pngBytes(head, ...more, c("IDAT", "pixels"), c("IEND")).arrayBuffer()));

  it("is how the picture is shown: turned when its file says so", async () => {
    expect(await size()).toEqual({ width: 300, height: 200 });
    expect(await size(turn(3))).toEqual({ width: 300, height: 200 });
    expect(await size(turn(6))).toEqual({ width: 200, height: 300 });
  });
});
