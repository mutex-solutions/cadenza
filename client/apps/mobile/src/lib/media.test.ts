import { describe, expect, it, vi } from "vitest";
import { asPending, mediaTitle, readPending, splitMedia } from "./media";

const deps = {
  toWebP: vi.fn(async (uri: string, width: number, height: number) => ({ uri: `${uri}.webp`, width, height })),
  sharpPNG: vi.fn(async () => new Blob(["x"])),
  readBlob: vi.fn(async () => new Blob(["x"])),
};
const small = async () => false;

describe("splitMedia", () => {
  it("keeps videos as files and converts photos to WebP", async () => {
    const out = await splitMedia(
      [
        { uri: "file:///a.jpg", type: "image", width: 4000, height: 3000, fileName: "IMG_1.jpg" },
        { uri: "file:///b.mp4", type: "video", width: 1920, height: 1080, fileName: "clip.mp4", mimeType: "video/mp4", fileSize: 1234 },
        { uri: "file:///c.MOV", type: "video", width: 1920, height: 1080 },
      ],
      deps,
      42,
    );
    expect(out.photos.map((p) => [p.name, p.type])).toEqual([["IMG_1.webp", "image/webp"]]);
    expect(out.files).toEqual([
      { uri: "file:///b.mp4", name: "clip.mp4", type: "video/mp4", size: 1234 },
      // A camera video in a QuickTime file is stored as plain bytes.
      { uri: "file:///c.MOV", name: "video-42-3.mov", type: "application/octet-stream", size: undefined },
    ]);
  });

  it("leaves PNGs for later: the account they go to says how they are kept", async () => {
    const picked = { uri: "file:///c/1.png", type: "image", width: 9, height: 9 };
    const out = await splitMedia([{ ...picked, fileName: "Screenshot 1.png", mimeType: "image/png", fileSize: 7 }, picked], deps, 42);
    expect(out.photos).toEqual([]);
    expect(out.files).toEqual([
      { uri: "file:///c/1.png", name: "Screenshot 1.png", type: "image/png", size: 7, photo: true },
      { uri: "file:///c/1.png", name: "photo-42-2.png", type: "image/png", size: undefined, photo: true },
    ]);
    expect(mediaTitle("camera", [picked], { files: out.files.slice(0, 1), photos: [] }, new Date(2026, 11, 20, 14, 5))).toBe(
      "Photo, 20 Dec 14:05",
    );
  });

  const at = new Date(2026, 11, 20, 14, 5);
  const photo = { data: new Blob(["x"]), name: "photo-1-1.webp", type: "image/webp" };
  const asset = (fileName: string | null) => ({ uri: "u", width: 1, height: 1, fileName });

  it("titles a camera upload by its time", () => {
    expect(mediaTitle("camera", [asset("IMG_1.jpg")], { files: [], photos: [photo] }, at)).toBe("Photo, 20 Dec 14:05");
    expect(mediaTitle("camera", [asset(null)], { files: [{ uri: "u", name: "v.mov", type: "x" }], photos: [] }, at)).toBe(
      "Video, 20 Dec 14:05",
    );
  });

  it.each(["1000000027.jpg", null, "  ", "2026-12-20 14.05.11.png", "3F2504E0-4F89-11D3-9A0C-0305E82C3301.heic"])(
    "titles a library photo the phone only numbered (%j) by the time",
    (name) => {
      expect(mediaTitle("library", [asset(name)], { files: [], photos: [photo] }, at)).toBe("Photo, 20 Dec 14:05");
      expect(mediaTitle("library", [asset(name), asset("b.jpg")], { files: [], photos: [photo, photo] }, at)).toBe("Photos, 20 Dec 14:05");
    },
  );

  it.each(["IMG_2041.jpg", "Beach at dusk.png", "Screenshot_20261220-140511.png"])("leaves a library photo named %j its name", (name) => {
    expect(mediaTitle("library", [asset(name)], { files: [], photos: [photo] }, at)).toBeUndefined();
  });
});

describe("readPending", () => {
  const file = { uri: "file:///a.md", name: "Kế hoạch.md", type: "application/octet-stream" };
  const reading = (text: string) => ({ ...deps, readBlob: async () => new Blob([text]) });

  it("gives the whole file under its own name", async () => {
    const out = await readPending({ ...file, size: 3 }, reading("abc"), small);
    expect({ name: out.name, size: out.data.size }).toEqual({ name: "Kế hoạch.md", size: 3 });
    expect((await readPending(file, reading("abc"), small)).data.size).toBe(3);
  });

  it.each([
    ["shorter than it should be", { size: 64 }, reading("File not found")],
    ["empty", {}, reading("")],
    ["unreadable", {}, { ...deps, readBlob: () => Promise.reject(new Error("gone")) }],
  ])("refuses a file that is %s, by name", async (_why, extra, d) => {
    await expect(readPending({ ...file, ...extra }, d, small)).rejects.toThrow(/^Kế hoạch\.md couldn't be read, so it wasn't uploaded/);
  });
});

describe("asPending", () => {
  it("attaches photos and videos as they were picked, a photo to be made ready when it goes up", () => {
    const size = { width: 9, height: 9 };
    expect(
      asPending(
        [
          { uri: "file:///1.HEIC", type: "image", ...size, fileName: "IMG_1.HEIC", mimeType: "image/heic", fileSize: 5 },
          { uri: "file:///2.jpg", type: "image", ...size },
          { uri: "file:///3.mov", type: "video", ...size, mimeType: "video/quicktime", fileSize: 8 },
          { uri: "file:///4.png", type: "image", ...size, mimeType: "image/png" },
        ],
        42,
      ),
    ).toEqual([
      { uri: "file:///1.HEIC", name: "IMG_1.HEIC", type: "application/octet-stream", size: 5, photo: true },
      { uri: "file:///2.jpg", name: "photo-42-2.jpg", type: "application/octet-stream", size: undefined, photo: true },
      { uri: "file:///3.mov", name: "video-42-3.mov", type: "application/octet-stream", size: 8 },
      { uri: "file:///4.png", name: "photo-42-4.png", type: "image/png", size: undefined, photo: true },
    ]);
  });
});
