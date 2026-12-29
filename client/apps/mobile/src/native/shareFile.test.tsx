import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { Platform } from "react-native";
import { Directory, File } from "expo-file-system";
import * as Sharing from "expo-sharing";
import { downloadToShare, openLocalFile, pickFolder, saveInto, shareFile, writeToShare } from "./shareFile";

const deleted: string[] = [];
const mockCopied: string[] = [];
const mockClosed: string[] = [];
const mockWritten: unknown[][] = [];
/** What the files of the phone hold, by their address; null: it can't be read. */
const mockBytes = new Map<string, number[] | null>();
const mockPreview = jest.fn(async (_uri: string, _options: { title?: string; mimeType?: string }) => undefined);

jest.mock("expo-file-system", () => {
  class FakeFile {
    uri: string;
    constructor(...parts: (string | { uri: string })[]) {
      this.uri = parts.map((p) => (typeof p === "string" ? p : p.uri)).join("/");
    }
    get exists() {
      return this.uri.endsWith("old.cadenza");
    }
    delete() {
      deleted.push(this.uri);
    }
    async write(...what: unknown[]) {
      mockWritten.push([this.uri, ...what]);
    }
    preview(options: { title?: string; mimeType?: string }) {
      return mockPreview(this.uri, options);
    }
    open(_mode: string) {
      const { uri } = this;
      let at = 0;
      return {
        readBytes: async (n: number) => {
          const all = mockBytes.get(uri);
          if (!all) throw new Error("can't read");
          const part = all.slice(at, at + Math.min(n, 2));
          at += part.length;
          return new Uint8Array(part);
        },
        writeBytes: async (part: Uint8Array) => void mockBytes.set(uri, [...(mockBytes.get(uri) ?? []), ...part]),
        close: () => mockClosed.push(uri),
      };
    }
    async copy(dest: { uri: string }) {
      mockCopied.push(`${this.uri} > ${dest.uri}`);
    }
    static downloadFileAsync = jest.fn(async (_url: string, dest: { uri: string }) => dest);
  }
  const FakeDirectory = { pickDirectoryAsync: jest.fn() };
  return {
    File: FakeFile,
    Directory: FakeDirectory,
    FileMode: { ReadOnly: "r", WriteOnly: "w" },
    Paths: { cache: { uri: "file:///cache" } },
  };
});
jest.mock("expo-sharing", () => ({ shareAsync: jest.fn(async () => undefined) }));

beforeEach(() => {
  deleted.length = 0;
  mockCopied.length = 0;
  mockClosed.length = 0;
  mockBytes.clear();
  jest.clearAllMocks();
});

describe("sharing a file from a link", () => {
  it("downloads the file and shares its local copy, not the link", async () => {
    const uri = await downloadToShare("https://cz.test/dl/x", "plan.cadenza");
    expect(File.downloadFileAsync).toHaveBeenCalledWith(
      "https://cz.test/dl/x",
      expect.objectContaining({ uri: "file:///cache/plan.cadenza" }),
      { signal: expect.anything() },
    );
    expect(uri).toBe("file:///cache/plan.cadenza");
    expect(Sharing.shareAsync).not.toHaveBeenCalled();
    await shareFile(uri, "plan.cadenza");
    expect(Sharing.shareAsync).toHaveBeenCalledWith(
      "file:///cache/plan.cadenza",
      expect.objectContaining({ mimeType: "application/octet-stream" }),
    );
  });

  it("fails when the download hangs, so Export doesn't stay busy", async () => {
    jest.useFakeTimers();
    try {
      jest.mocked(File.downloadFileAsync).mockImplementationOnce(() => new Promise(() => undefined));
      const hung = expect(downloadToShare("https://cz.test/dl/x", "plan.cadenza")).rejects.toThrow("Can't reach");
      await jest.advanceTimersByTimeAsync(10 * 60_000);
      await hung;
    } finally {
      jest.useRealTimers();
    }
  });

  it("puts bytes the app has read on the phone, in place of an earlier export of the same name", async () => {
    const bytes = new TextEncoder().encode("%CDZ");
    expect(await writeToShare(bytes, "old.cadenza")).toBe("file:///cache/old.cadenza");
    expect(deleted).toEqual(["file:///cache/old.cadenza"]);
    expect(mockWritten).toEqual([["file:///cache/old.cadenza", bytes]]);
  });

  it("replaces an earlier export of the same name", async () => {
    await downloadToShare("https://cz.test/dl/y", "old.cadenza");
    expect(deleted).toEqual(["file:///cache/old.cadenza"]);
  });
});

describe("opening a file that is on the phone", () => {
  it("shows it in the system's viewer under its name", async () => {
    await openLocalFile("file:///cache/open/notes.pdf", "notes.pdf", "application/pdf");
    expect(mockPreview).toHaveBeenCalledWith("file:///cache/open/notes.pdf", { title: "notes.pdf", mimeType: "application/pdf" });
    expect(Sharing.shareAsync).not.toHaveBeenCalled();
  });

  it("offers it to other apps when the system can't show it", async () => {
    mockPreview.mockRejectedValueOnce(new Error("The file cannot be previewed"));
    await openLocalFile("file:///cache/open/code.zip", "code.zip", "application/zip");
    expect(Sharing.shareAsync).toHaveBeenLastCalledWith(
      "file:///cache/open/code.zip",
      expect.objectContaining({ mimeType: "application/zip", UTI: "public.data", dialogTitle: "code.zip" }),
    );
  });
});

describe("saving a file in a folder of the phone", () => {
  const pick = () => jest.mocked(Directory.pickDirectoryAsync);

  it("puts the file in the picked folder with its name and type", async () => {
    const createFile = jest.fn((name: string, _type: string | null) => new File(`content://pictures/${name}`));
    pick().mockResolvedValueOnce({ createFile } as never);
    const folder = await pickFolder();
    await saveInto(folder!, "file:///cache/a.png", "a.png", "image/png");
    expect(createFile).toHaveBeenCalledWith("a.png", "image/png");
    expect(mockCopied).toEqual(["file:///cache/a.png > content://pictures/a.png"]);
  });

  describe("on Android, where a copy deletes the new file and then can't write it", () => {
    const folder = (name: string) => ({ createFile: () => new File(`content://pictures/${name}`) }) as never;
    beforeEach(() => void jest.replaceProperty(Platform, "OS", "android"));
    afterEach(() => void jest.restoreAllMocks());

    it("writes the whole file into the new one", async () => {
      mockBytes.set("file:///cache/a.png", [1, 2, 3, 4, 5]);
      await saveInto(folder("a.png"), "file:///cache/a.png", "a.png", "image/png");
      expect(mockBytes.get("content://pictures/a.png")).toEqual([1, 2, 3, 4, 5]);
      expect(mockCopied).toEqual([]);
      expect(mockClosed).toEqual(["content://pictures/a.png", "file:///cache/a.png"]);
    });

    it("leaves no empty file in the folder when it fails", async () => {
      mockBytes.set("file:///cache/a.png", null);
      await expect(saveInto(folder("old.cadenza"), "file:///cache/a.png", "a.png", "image/png")).rejects.toThrow(
        "Couldn't save the file there.",
      );
      expect(deleted).toEqual(["content://pictures/old.cadenza"]);
      expect(mockClosed).toHaveLength(2);
    });
  });

  it("takes going back for no folder, and says every other failure in plain words", async () => {
    pick().mockRejectedValueOnce(new Error("File picking was cancelled by the user"));
    expect(await pickFolder()).toBeUndefined();
    pick().mockRejectedValueOnce(new Error("No activity"));
    await expect(pickFolder()).rejects.toThrow("Couldn't open your folders. Try again.");
  });
});

it("tells the apps of the share sheet what kind of file it is", async () => {
  await shareFile("file:///cache/a.png", "a.png", "image/png");
  expect(Sharing.shareAsync).toHaveBeenLastCalledWith("file:///cache/a.png", expect.objectContaining({ mimeType: "image/png" }));
});
