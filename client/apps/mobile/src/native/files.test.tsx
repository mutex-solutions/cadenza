import { expect, it, jest } from "@jest/globals";
import * as DocumentPicker from "expo-document-picker";
import { pickFiles } from "./files";

jest.mock("expo-document-picker", () => ({ getDocumentAsync: jest.fn() }));
jest.mock("./photos", () => ({ photoDeps: {} }));

it("knows a picked web page by its name when the phone gives no type", async () => {
  const asset = (name: string, mimeType?: string) => ({ uri: `file:///${name}`, name, mimeType, size: 9, lastModified: 0 });
  jest.mocked(DocumentPicker.getDocumentAsync).mockResolvedValue({
    canceled: false,
    assets: [asset("page.html"), asset("Page.HTM", "application/octet-stream"), asset("notes.txt", "text/plain")],
  });
  expect((await pickFiles()).map((f) => f.type)).toEqual(["text/html", "text/html", "application/octet-stream"]);
});
