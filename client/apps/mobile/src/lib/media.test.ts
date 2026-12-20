import { describe, expect, it, vi } from "vitest";
import { cameraUploadTitle, splitMedia } from "./media";

const deps = {
  toWebP: vi.fn(async (uri: string, width: number, height: number) => ({ uri: `${uri}.webp`, width, height })),
  readBlob: vi.fn(async () => new Blob(["x"])),
};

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

  it("titles a camera upload by its time (QA F9)", () => {
    const at = new Date(2026, 11, 20, 14, 5);
    const photo = { data: new Blob(["x"]), name: "photo-1-1.webp", type: "image/webp" };
    expect(cameraUploadTitle({ files: [], photos: [photo] }, at)).toBe("Photo, 20 Dec 14:05");
    expect(cameraUploadTitle({ files: [{ uri: "u", name: "v.mov", type: "x" }], photos: [] }, at)).toBe("Video, 20 Dec 14:05");
  });
});
