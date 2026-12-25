import { describe, expect, it, vi } from "vitest";
import { readPending } from "./media";
import { cameraTitle, isPhotoFile, isPng, preparePhoto, preparePhotoFile, type PhotoDeps } from "./photo";

/**
 * A JPEG as a phone camera writes it with Location on: SOI, then an EXIF
 * APP1 segment whose IFD0 points at a GPS IFD with latitude N 48°51'24"
 * and longitude E 2°21'3", then a stand-in for the image data.
 */
function jpegWithGps(): Uint8Array<ArrayBuffer> {
  const tiff: number[] = [];
  const u16 = (n: number) => tiff.push(n & 0xff, (n >> 8) & 0xff);
  const u32 = (n: number) => tiff.push(n & 0xff, (n >> 8) & 0xff, (n >> 16) & 0xff, (n >>> 24) & 0xff);
  tiff.push(0x49, 0x49); // little endian
  u16(42);
  u32(8); // IFD0 at 8
  u16(1); // one entry: GPSInfo
  u16(0x8825);
  u16(4);
  u32(1);
  u32(26);
  u32(0); // no next IFD
  // GPS IFD at 26: LatitudeRef, Latitude, LongitudeRef, Longitude.
  u16(4);
  const rationals = 26 + 2 + 4 * 12 + 4;
  u16(1);
  u16(2);
  u32(2);
  tiff.push(0x4e, 0, 0, 0); // "N"
  u16(2);
  u16(5);
  u32(3);
  u32(rationals);
  u16(3);
  u16(2);
  u32(2);
  tiff.push(0x45, 0, 0, 0); // "E"
  u16(4);
  u16(5);
  u32(3);
  u32(rationals + 24);
  u32(0);
  for (const [n, d] of [
    [48, 1],
    [51, 1],
    [24, 1],
    [2, 1],
    [21, 1],
    [3, 1],
  ] as const) {
    u32(n);
    u32(d);
  }
  const exif = [0x45, 0x78, 0x69, 0x66, 0, 0, ...tiff];
  const len = exif.length + 2;
  return new Uint8Array([0xff, 0xd8, 0xff, 0xe1, len >> 8, len & 0xff, ...exif, 0xff, 0xda, 1, 2, 3, 0xff, 0xd9]);
}

/** Whether bytes hold an EXIF block with a GPS IFD pointer (tag 0x8825). */
function hasGps(bytes: Uint8Array): boolean {
  for (let i = 0; i + 1 < bytes.length; i++) if (bytes[i] === 0x25 && bytes[i + 1] === 0x88) return true;
  return false;
}

/** A phone that re-encodes images: decoding and encoding are the platform's; the original's bytes live at file:///IMG_0003.jpeg. */
function phone(original: Uint8Array<ArrayBuffer>): PhotoDeps & { reads: string[] } {
  const reads: string[] = [];
  return {
    reads,
    measure: vi.fn(async () => ({ width: 4032, height: 3024 })),
    toWebP: vi.fn(async (uri: string, width: number, height: number) => ({ uri: `${uri}.${width}.webp`, width, height })),
    sharpPNG: vi.fn(async () => new Blob([new Uint8Array([0x89])], { type: "image/png" })),
    readBlob: vi.fn(async (uri: string) => {
      reads.push(uri);
      return uri.endsWith(".webp") ? new Blob([new Uint8Array([0x52, 0x49, 0x46, 0x46])], { type: "image/webp" }) : new Blob([original]);
    }),
  };
}

const keep = async () => true;

describe("PNG pictures", () => {
  const shot = { uri: "file:///shot.png", name: "Shot 1.PNG", type: "image/png" };

  it("stay PNG in their own size when the account keeps them sharp", async () => {
    const d = phone(new Uint8Array([1]));
    const item = await preparePhotoFile(shot, d, keep);
    expect([item.name, item.type]).toEqual(["Shot 1.png", "image/png"]);
    expect([item.width, item.height]).toEqual([4032, 3024]);
    expect(d.sharpPNG).toHaveBeenCalledWith("file:///shot.png");
    expect(d.toWebP).toHaveBeenCalledTimes(1); // the preview
    expect(d.reads).toEqual(["file:///shot.png.640.webp"]);
  });

  it("become WebP when the account wants smaller files", async () => {
    const d = phone(new Uint8Array([1]));
    const item = await preparePhotoFile(shot, d, async () => false);
    expect([item.name, item.type]).toEqual(["Shot 1.webp", "image/webp"]);
    expect([item.width, item.height]).toEqual([2560, 1920]);
    expect(d.sharpPNG).not.toHaveBeenCalled();
  });

  it("become WebP when they can't be kept, as one too big to store", async () => {
    const d = phone(new Uint8Array([1]));
    d.sharpPNG = async () => null;
    expect((await preparePhotoFile(shot, d, keep)).type).toBe("image/webp");
  });

  it("are known by type, or by name when the type says nothing", () => {
    expect(isPng({ mimeType: "image/png", name: "a" })).toBe(true);
    expect(isPng({ mimeType: "image/jpeg", name: "a.png" })).toBe(false);
    expect(isPng({ mimeType: "application/octet-stream", name: "a.PNG" })).toBe(true);
    expect(isPng({ name: "a.jpg" })).toBe(false);
  });
});

describe("a reply's PNG", () => {
  it("is known by its place on the phone when the picker names neither type nor file, as in Add", async () => {
    const picked = { uri: "file:///c/1.png", width: 3000, height: 40, fileName: null };
    expect((await preparePhoto(picked, 0, phone(new Uint8Array([1])), keep)).type).toBe("image/png");
  });
});

describe("photos shared in or picked in Files (QA F5: GPS kept)", () => {
  it("the fixture really carries GPS", () => {
    expect(hasGps(jpegWithGps())).toBe(true);
  });

  it("re-encodes a shared JPEG to WebP and never reads, so never uploads, its original bytes", async () => {
    const d = phone(jpegWithGps());
    const item = await readPending({ uri: "file:///IMG_0003.jpeg", name: "IMG_0003.jpeg", type: "image/jpeg", photo: true }, d, keep);
    expect(item.type).toBe("image/webp");
    expect(item.name).toBe("IMG_0003.webp");
    expect(d.toWebP).toHaveBeenCalledWith("file:///IMG_0003.jpeg", 2560, 1920, expect.any(Number));
    expect(d.reads).not.toContain("file:///IMG_0003.jpeg");
    expect(hasGps(new Uint8Array(await item.data.arrayBuffer()))).toBe(false);
    expect(item.preview).toBeDefined();
  });

  it("uploads other files as they are", async () => {
    const d = phone(new Uint8Array([1, 2, 3]));
    const item = await readPending({ uri: "file:///a.pdf", name: "a.pdf", type: "application/pdf" }, d, keep);
    expect(item).toMatchObject({ name: "a.pdf", type: "application/pdf" });
    expect(d.toWebP).not.toHaveBeenCalled();
  });

  it("refuses an image it can't read rather than send it with its metadata", async () => {
    const d = phone(jpegWithGps());
    d.measure = vi.fn(async () => Promise.reject(new Error("decode")));
    await expect(preparePhotoFile({ uri: "file:///x.heic", name: "x.heic" }, d, keep)).rejects.toThrow(
      "x.heic couldn't be read as an image",
    );
    expect(d.reads).toEqual([]);
  });

  it("knows photos by type, or by name when the type says nothing", () => {
    expect(isPhotoFile("image/jpeg", "a")).toBe(true);
    expect(isPhotoFile("image/png", "a")).toBe(true);
    expect(isPhotoFile("image/heic", "a")).toBe(true);
    expect(isPhotoFile("image/gif", "a.gif")).toBe(false);
    expect(isPhotoFile("image/svg+xml", "a.svg")).toBe(false);
    expect(isPhotoFile("application/octet-stream", "IMG_1.HEIC")).toBe(true);
    expect(isPhotoFile(null, "IMG_1.jpg")).toBe(true);
    expect(isPhotoFile("text/plain", "notes.txt")).toBe(false);
  });
});

describe("cameraTitle (QA F9)", () => {
  it("names what the camera took by its time", () => {
    expect(cameraTitle("Photo", new Date(2026, 11, 20, 14, 5))).toBe("Photo, 20 Dec 14:05");
    expect(cameraTitle("Video", new Date(2026, 0, 3, 9, 30))).toBe("Video, 3 Jan 09:30");
  });
});
