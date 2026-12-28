import { expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ApiError, uploadFiles } from "@cadenza/app-transport";
import type { CatalogEntry } from "@cadenza/app-transport/api";
import { pickPhotos } from "../../native/photos";
import { ShellContext } from "../../app/shell";
import { fakeShell } from "../../test/artifact";
import { SafeArea } from "../../test/safeArea";
import { fakeClient, InSource } from "../../test/source";
import { PageForm } from "./PageForm";

/** React Native's, which Node does not have. */
class Reader {
  result = "";
  onload = () => undefined;
  readAsDataURL(blob: Blob) {
    void blob.arrayBuffer().then((b) => {
      this.result = `data:application/octet-stream;base64,${btoa(String.fromCharCode(...new Uint8Array(b)))}`;
      this.onload();
    });
  }
}
Object.assign(globalThis, { FileReader: Reader });

let shown: { resolveFile: (sha256: string) => Promise<string> } | undefined;
jest.mock("../artifact/PostWebView", () => ({
  PostWebView: (p: typeof shown) => {
    shown = p;
    return null;
  },
}));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));
jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));

const entry: CatalogEntry = { kind: "block", name: "trip", version: 1, group: "yours", source: "agent", use_for: "" };
async function open(fields: object[], more: Record<string, unknown> = {}, title?: string) {
  const { client } = fakeClient({ "catalog-item": { entry, definition: { fields }, versions: [], used_in: [] }, ...more });
  await render(
    <ShellContext.Provider value={fakeShell()}>
      <InSource client={client} sourceId="s1">
        <PageForm entry={{ ...entry, title }} source="Home" onClose={jest.fn()} onBack={jest.fn()} />
      </InSource>
    </ShellContext.Provider>,
    { wrapper: SafeArea },
  );
}

it("is headed by the title of the block", async () => {
  await open([{ name: "day", type: "text" }], {}, "Chuyến đi");
  expect(await screen.findByText("New from Chuyến đi")).toBeTruthy();
});
it("shows a picture that was just chosen, which no server gives out yet", async () => {
  const ref = (n: string) => ({ name: `${n}.webp`, sha256: n, preview_sha256: `${n}-small`, size: 3, type: "image/webp" });
  const view = {
    slots: [
      { block: "image", value: { file: ref("new") } },
      { block: "image", value: { file: ref("old") } },
    ],
  };
  const gone = () => Promise.reject(new ApiError("not_found", "file not found", 404));
  await open([{ name: "photo", type: "picture" }], { "page-preview": { view }, "file-url": gone });
  jest
    .mocked(pickPhotos)
    .mockResolvedValue([{ data: new Blob(["large"]), preview: new Blob(["small"]), name: "new.webp", type: "image/webp" }]);
  jest.mocked(uploadFiles).mockResolvedValue([ref("new")]);
  await fireEvent.press(await screen.findByText("Choose Photo"));
  await screen.findByText("Remove new.webp");
  await fireEvent.press(screen.getByText("Page"));
  await waitFor(() => expect(shown).toBeTruthy());
  const small = `data:image/webp;base64,${btoa("small")}`;
  expect(await shown!.resolveFile("new")).toBe(small);
  expect(await shown!.resolveFile("new-small")).toBe(small);
  // One of a form kept from before the app was closed: nothing failed, so nothing says so.
  const settled = jest.fn();
  void shown!
    .resolveFile("old")
    .finally(() => settled())
    .catch(() => undefined);
  await act(async () => new Promise((r) => setImmediate(() => r(undefined))));
  expect(settled).not.toHaveBeenCalled();
  await expect(shown!.resolveFile("else")).rejects.toThrow("file not found");
});
it("says once what is wrong with a chart, in a place that is there before", async () => {
  await open([{ name: "seats", type: "chart" }]);
  const type = async (label: string, text: string) => fireEvent.changeText(await screen.findByLabelText(label), text);
  await type("Column 1", "Day");
  await type("Column 2", "Seats");
  await type("Row 1, Day", "Friday");
  await type("Row 1, Seats", "many");
  const wrong = await screen.findAllByText(/is not a number/);
  expect(wrong).toHaveLength(1);
  const room = wrong[0]!.parent!;
  const { minHeight } = room.props.style as { minHeight: number };
  expect(minHeight).toBeGreaterThanOrEqual(48);
  await type("Row 1, Seats", "72");
  expect(screen.queryByText(/is not a number/)).toBeNull();
});
it("never shows what the server tells agents", async () => {
  const invalid = new ApiError("invalid", 'slot "photo" needs field "file"', 400, 'pass {"file": {"sha256": "<hex>"}}');
  await open([{ name: "note", label: "Note", type: "text" }], {
    "page-preview": () => Promise.reject(invalid),
    "page-new": () => Promise.reject(invalid),
  });
  await fireEvent.changeText(await screen.findByLabelText("Note"), "Hue");
  await fireEvent.changeText(screen.getByLabelText("Title"), "Trip");
  await fireEvent.press(screen.getByText("Page"));
  const plain = "This page can't be shown yet. Check what you filled in.";
  expect(await screen.findByText(plain)).toBeTruthy();
  await fireEvent.press(screen.getByText("Create"));
  await waitFor(() => expect(screen.getAllByText(plain)).toHaveLength(2));
  expect(screen.queryByText(/needs field|sha256/)).toBeNull();
});
