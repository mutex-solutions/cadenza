import { describe, expect, it, jest } from "@jest/globals";
import { File } from "expo-file-system";
import * as Sharing from "expo-sharing";
import { downloadToShare, shareFile } from "./shareFile";

const deleted: string[] = [];

jest.mock("expo-file-system", () => {
  class FakeFile {
    uri: string;
    constructor(dir: { uri: string }, name: string) {
      this.uri = `${dir.uri}/${name}`;
    }
    get exists() {
      return this.uri.endsWith("old.cadenza");
    }
    delete() {
      deleted.push(this.uri);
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
    );
    expect(uri).toBe("file:///cache/plan.cadenza");
    expect(Sharing.shareAsync).not.toHaveBeenCalled();
    await shareFile(uri, "plan.cadenza");
    expect(Sharing.shareAsync).toHaveBeenCalledWith(
      "file:///cache/plan.cadenza",
      expect.objectContaining({ mimeType: "application/octet-stream" }),
    );
  });

  it("replaces an earlier export of the same name", async () => {
    await downloadToShare("https://cz.test/dl/y", "old.cadenza");
    expect(deleted).toEqual(["file:///cache/old.cadenza"]);
  });
});
