import { expect, it, jest } from "@jest/globals";
import * as DocumentPicker from "expo-document-picker";
import { sha256Hex } from "@cadenza/app-transport";
import { pickFiles, readFiles } from "./files";

jest.mock("expo-document-picker", () => ({ getDocumentAsync: jest.fn() }));
jest.mock("./photos", () => ({ photoDeps: { readBlob: async () => new Blob(["abc"]) } }));
const mockRead = jest.fn(async (_uri: string) => Uint8Array.of(97, 98, 99).buffer);
jest.mock("expo-file-system", () => ({
  File: function (mockUri: string) {
    return { arrayBuffer: () => mockRead(mockUri) };
  },
}));

const picked = { uri: "file:///a.bin", name: "a.bin", type: "application/octet-stream", size: 3 };
const never = async () => false;

it("reads a file's bytes from the phone's storage when they are hashed, not through text", async () => {
  const [item] = await readFiles([picked], never);
  expect(await sha256Hex(item!.data, null)).toBe("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
  expect(mockRead.mock.calls).toEqual([["file:///a.bin"]]);
});

it("says so in a sentence when the file went meanwhile", async () => {
  const [item] = await readFiles([picked], never);
  mockRead.mockRejectedValueOnce(new Error("java.io.FileNotFoundException"));
  await expect(sha256Hex(item!.data, null)).rejects.toThrow("Couldn't read the file. Try adding it again.");
});

it("knows a picked web page by its name when the phone gives no type", async () => {
  const asset = (name: string, mimeType?: string) => ({ uri: `file:///${name}`, name, mimeType, size: 9, lastModified: 0 });
  jest.mocked(DocumentPicker.getDocumentAsync).mockResolvedValue({
    canceled: false,
    assets: [asset("page.html"), asset("Page.HTM", "application/octet-stream"), asset("notes.txt", "text/plain")],
  });
  expect((await pickFiles()).map((f) => f.type)).toEqual(["text/html", "text/html", "application/octet-stream"]);
});
