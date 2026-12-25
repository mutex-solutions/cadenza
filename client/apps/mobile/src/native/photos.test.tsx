import { afterEach, expect, it, jest } from "@jest/globals";
import { pngBytes, pngChunk } from "@cadenza/app-state/test/png";
import { preparePhotoFile } from "../lib/photo";
import { photoDeps } from "./photos";

/** The phone's files by path. */
const mockFiles = new Map<string, Uint8Array>();
jest.mock("expo-file-system", () => {
  class File {
    uri: string;
    constructor(...parts: string[]) {
      this.uri = parts.join("/");
    }
    async bytes() {
      return mockFiles.get(this.uri);
    }
    async write(data: Uint8Array) {
      mockFiles.set(this.uri, data);
    }
    get exists() {
      return mockFiles.has(this.uri);
    }
    delete() {
      mockFiles.delete(this.uri);
    }
  }
  return { File, Paths: { cache: "file:///cache" } };
});

jest.mock("expo-image-picker", () => ({}));
// Android's image tool draws one picture: whatever it saves has lost the other frames.
jest.mock("expo-image-manipulator", () => {
  const drawn = {
    width: 9,
    height: 9,
    saveAsync: async () => {
      mockFiles.set("file:///drawn", new Uint8Array([1]));
      return { uri: "file:///drawn", width: 9, height: 9 };
    },
  };
  const context = { resize: () => context, renderAsync: async () => drawn };
  return { ImageManipulator: { manipulate: () => context }, SaveFormat: { PNG: "png", WEBP: "webp" } };
});

const real = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = real;
});
const answer = (ok: boolean, size: number) => {
  globalThis.fetch = (async () => ({ ok, blob: async () => ({ size }) })) as unknown as typeof fetch;
};

it("reads a file on the phone", async () => {
  answer(true, 64);
  expect((await photoDeps.readBlob("file:///a")).size).toBe(64);
});

it.each([
  ["missing: the answer's error text is not the file", false, 14],
  ["empty", true, 0],
])("refuses a file that is %s", async (_why, ok, size) => {
  answer(ok, size);
  await expect(photoDeps.readBlob("file:///a")).rejects.toThrow(/couldn't be read, so it wasn't added/);
});

it("keeps every frame of an animated PNG, without its author, and leaves no copy behind", async () => {
  const frames = [pngChunk("IHDR"), pngChunk("acTL"), pngChunk("fcTL"), pngChunk("IDAT", "one"), pngChunk("fdAT", "two"), pngChunk("IEND")];
  const raw = async (b: Blob) => new Uint8Array(await b.arrayBuffer());
  mockFiles.set("file:///moving.png", await raw(pngBytes(...frames.slice(0, 1), pngChunk("tEXt", "Author Secret"), ...frames.slice(1))));
  globalThis.fetch = (async (uri: string) => {
    const bytes = mockFiles.get(uri)!;
    return { ok: true, blob: async () => ({ size: bytes.length, bytes }) };
  }) as unknown as typeof fetch;
  const item = await preparePhotoFile({ uri: "file:///moving.png", name: "moving.png", type: "image/png" }, photoDeps, async () => true);
  expect(item.type).toBe("image/png");
  expect((item.data as unknown as { bytes: Uint8Array }).bytes).toEqual(await raw(pngBytes(...frames)));
  expect([...mockFiles.keys()].sort()).toEqual(["file:///drawn", "file:///moving.png"]);
});
