import { describe, expect, it, jest } from "@jest/globals";
import { File } from "expo-file-system";
import * as Sharing from "expo-sharing";
import { downloadToShare, openLocalFile, shareFile } from "./shareFile";

const deleted: string[] = [];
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
    preview(options: { title?: string; mimeType?: string }) {
      return mockPreview(this.uri, options);
    }
    static downloadFileAsync = jest.fn(async (_url: string, dest: { uri: string }) => dest);
  }
  return { File: FakeFile, Paths: { cache: { uri: "file:///cache" } } };
});
jest.mock("expo-sharing", () => ({ shareAsync: jest.fn(async () => undefined) }));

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

  it("replaces an earlier export of the same name", async () => {
    await downloadToShare("https://cz.test/dl/y", "old.cadenza");
    expect(deleted).toEqual(["file:///cache/old.cadenza"]);
  });
});

describe("opening a file that is on the phone", () => {
  it("shows it in the system's viewer under its name", async () => {
    await openLocalFile("file:///cache/open/notes.pdf", "notes.pdf", "application/pdf");
    expect(mockPreview).toHaveBeenCalledWith("file:///cache/open/notes.pdf", { title: "notes.pdf", mimeType: "application/pdf" });
    expect(Sharing.shareAsync).toHaveBeenCalledTimes(1);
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
