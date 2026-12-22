import { describe, expect, it } from "vitest";
import { sharedAction } from "./shared";

describe("sharedAction", () => {
  it("uploads shared files, with file:// paths and stored types", () => {
    const out = sharedAction({
      files: [
        { fileName: "plan.pdf", mimeType: "application/pdf", path: "/data/user/0/solutions.mutex.cadenza/cache/plan.pdf", size: 100 },
        { fileName: "a.docx", mimeType: "application/msword", path: "file:///tmp/a.docx", size: null },
      ],
      text: "ignored",
    });
    expect(out).toEqual({
      kind: "files",
      files: [
        { uri: "file:///data/user/0/solutions.mutex.cadenza/cache/plan.pdf", name: "plan.pdf", type: "application/pdf", size: 100 },
        { uri: "file:///tmp/a.docx", name: "a.docx", type: "application/octet-stream", size: undefined },
      ],
    });
  });

  it("marks shared photos to re-encode, so their GPS never leaves the phone (QA F5)", () => {
    const out = sharedAction({
      files: [
        { fileName: "IMG_0003.jpeg", mimeType: "image/jpeg", path: "/tmp/IMG_0003.jpeg", size: 3_000_000 },
        { fileName: "IMG_0004.HEIC", mimeType: "", path: "/tmp/IMG_0004.HEIC", size: null },
        { fileName: "a.gif", mimeType: "image/gif", path: "/tmp/a.gif", size: 10 },
      ],
    });
    expect(out.kind === "files" && out.files.map((f) => [f.name, !!f.photo])).toEqual([
      ["IMG_0003.jpeg", true],
      ["IMG_0004.HEIC", true],
      ["a.gif", false],
    ]);
  });

  it("takes a file Android shared without a name, a type or a copy of its own", () => {
    const out = sharedAction({
      files: [
        { fileName: null, mimeType: null, path: "content://com.android.providers.media.documents/document/image%3A33", size: null },
        { mimeType: "image/jpeg", path: "file:///data/user/0/solutions.mutex.cadenza/cache/IMG_1.jpg?x=1" },
        { fileName: " ", mimeType: "application/pdf", path: "/cache/plan.pdf", size: 9 },
        { fileName: "lost.txt", path: null },
      ],
    });
    expect(out).toEqual({
      kind: "files",
      files: [
        {
          uri: "content://com.android.providers.media.documents/document/image%3A33",
          name: "Shared file 1",
          type: "application/octet-stream",
          size: undefined,
        },
        {
          uri: "file:///data/user/0/solutions.mutex.cadenza/cache/IMG_1.jpg?x=1",
          name: "IMG_1.jpg",
          type: "image/jpeg",
          size: undefined,
          photo: true,
        },
        { uri: "file:///cache/plan.pdf", name: "plan.pdf", type: "application/pdf", size: 9 },
      ],
    });
    expect(sharedAction({ files: [{ fileName: "lost.txt", path: null }] })).toEqual({ kind: "none" });
  });

  it("opens a shared link (Share → Cadenza on a link)", () => {
    expect(sharedAction({ webUrl: "https://cadenza.mutex.solutions/a/abcd1234" })).toEqual({
      kind: "link",
      text: "https://cadenza.mutex.solutions/a/abcd1234",
    });
    expect(sharedAction({ text: " https://x.example.com/a/abcd1234 " })).toEqual({
      kind: "link",
      text: "https://x.example.com/a/abcd1234",
    });
  });

  it("does nothing with plain text", () => {
    expect(sharedAction({ text: "hello" })).toEqual({ kind: "none" });
    expect(sharedAction({})).toEqual({ kind: "none" });
  });
});
