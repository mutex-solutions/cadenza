import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { uploadFiles } from "@cadenza/app-transport";
import { pickFiles, readFiles } from "../../native/files";
import { shareFileFromUrl } from "../../native/shareFile";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { cadenzaFileName, ExportSheet } from "./ExportSheet";
import { OpenFileSheet } from "./OpenFileSheet";
import { SaveCopySheet } from "./SaveCopySheet";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/shareFile", () => ({ shareFileFromUrl: jest.fn(async () => undefined) }));
jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<typeof import("@cadenza/app-transport")>("@cadenza/app-transport"),
  uploadFiles: jest.fn(),
}));

const REF = { sha256: "ab", name: "plan.cadenza", type: "application/octet-stream", size: 10 };
const SENDER = { name: "Mai Tran", fingerprint: "MT-12", new: true };

afterEach(() => {
  jest.restoreAllMocks();
});

describe("cadenzaFileName", () => {
  it("slugs the title", () => {
    expect(cadenzaFileName("Launch plan: Q1!")).toBe("launch-plan-q1.cadenza");
    expect(cadenzaFileName("!!!")).toBe("artifact.cadenza");
  });
});

describe("ExportSheet", () => {
  it("exports the latest version and hands the file itself to the share sheet, not a link", async () => {
    const client = fakeClient({ "artifact-export": () => ({ file: REF, url: "https://cz.test/dl/x", sender_name: "Me", note: "" }) });
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client, shell: fakeShell() });
    expect(screen.getByText("plan.cadenza")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("export-save"));
    await waitFor(() => expect(shareFileFromUrl).toHaveBeenCalledWith("https://cz.test/dl/x", "plan.cadenza"));
    expect(client.call).toHaveBeenCalledWith("artifact-export", { params: { id: "t1" }, body: {} });
  });

  it("says why when the file can't be shared", async () => {
    jest.mocked(shareFileFromUrl).mockRejectedValueOnce(new Error("Download failed"));
    const client = fakeClient({ "artifact-export": () => ({ file: REF, url: "https://cz.test/dl/x", sender_name: "Me", note: "" }) });
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client, shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    expect(await screen.findByText("Download failed.")).toBeTruthy();
  });
});

describe("OpenFileSheet", () => {
  it("ignores cancellation but explains a wrong file before reading or uploading it", async () => {
    jest
      .mocked(pickFiles)
      .mockResolvedValueOnce([])
      .mockResolvedValueOnce([{ uri: "f", name: "plan.txt", type: "text/plain" }]);
    await renderInApp(<OpenFileSheet visible onClose={jest.fn()} />, { client: fakeClient({}), shell: fakeShell() });
    const choose = screen.getByTestId("open-file-choose");
    await fireEvent.press(choose);
    expect(screen.queryByText("Choose a .cadenza file.")).toBeNull();
    await fireEvent.press(choose);
    expect(screen.getByText("Choose a .cadenza file.")).toBeTruthy();
    expect(readFiles).not.toHaveBeenCalled();
    expect(uploadFiles).not.toHaveBeenCalled();
  });

  it("opens a file from someone known at once", async () => {
    jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
    jest.mocked(readFiles).mockResolvedValue([]);
    jest.mocked(uploadFiles).mockResolvedValue([REF]);
    const client = fakeClient({
      "artifact-file-open": () => ({ status: "opened", title: "Plan", version: 1, files: 0, sender: SENDER, artifact_id: "t9" }),
    });
    const shell = fakeShell();
    await renderInApp(<OpenFileSheet visible onClose={jest.fn()} />, { client, shell });
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t9" }));
  });

  it("asks before opening a file from someone new", async () => {
    jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
    jest.mocked(readFiles).mockResolvedValue([]);
    jest.mocked(uploadFiles).mockResolvedValue([REF]);
    const client = fakeClient({
      "artifact-file-open": (o) =>
        (o as { body: { accept: boolean } }).body.accept
          ? { status: "opened", title: "Plan", version: 1, files: 0, sender: SENDER, artifact_id: "t9" }
          : { status: "new_sender", title: "Plan", version: 2, files: 1, sender: SENDER },
    });
    const shell = fakeShell();
    await renderInApp(<OpenFileSheet visible onClose={jest.fn()} />, { client, shell });
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    expect(await screen.findByText(/is new to you/)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("open-file-accept"));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t9" }));
  });
});

describe("SaveCopySheet", () => {
  it("exports here, uploads and opens it on the chosen source", async () => {
    const client = fakeClient({
      "artifact-export": () => ({ file: REF, url: "https://cz.test/dl/x", sender_name: "Me", note: "" }),
      "artifact-file-open": () => ({ status: "opened", title: "Plan", version: 1, files: 0, sender: SENDER, artifact_id: "c1" }),
    });
    const fetchMock = jest.fn(async (_url: string) => ({ ok: true, blob: async () => new Blob(["x"]) }));
    globalThis.fetch = fetchMock as unknown as typeof fetch;
    jest.mocked(uploadFiles).mockResolvedValue([REF]);
    const conns = { home: { client, signedIn: true, source: { id: "home", name: "Home" } } };
    const shell = fakeShell({ sources: { list: [{ id: "home", name: "Home", url: "http://cz.test", addedAt: 0 }], conns } as never });
    await renderInApp(<SaveCopySheet from={{ source: "home", id: "t1", title: "Plan" }} onClose={jest.fn()} />, { client, shell });
    await fireEvent.press(screen.getByTestId("save-copy"));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "home", id: "c1" }));
    expect(fetchMock).toHaveBeenCalledWith("https://cz.test/dl/x");
    expect(client.call).toHaveBeenCalledWith("artifact-file-open", { body: { file: REF, accept: true } });
  });

  it("tells two servers on one computer apart by their address", async () => {
    const one = { client: fakeClient({}), signedIn: true, source: { id: "192.168.1.5:8080", name: "Cadenza" } };
    const two = { client: fakeClient({}), signedIn: true, source: { id: "192.168.1.5:9090", name: "Cadenza" } };
    const list = [
      { id: "192.168.1.5:8080", name: "Cadenza", url: "http://192.168.1.5:8080", addedAt: 0 },
      { id: "192.168.1.5:9090", name: "Cadenza", url: "http://192.168.1.5:9090", addedAt: 1 },
    ];
    const shell = fakeShell({ sources: { list, conns: { [one.source.id]: one, [two.source.id]: two } } as never });
    await renderInApp(<SaveCopySheet from={{ source: one.source.id, id: "t1", title: "Plan" }} onClose={jest.fn()} />, { shell });
    expect(screen.getByRole("radio", { name: "Cadenza, 192.168.1.5:8080" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "Cadenza, 192.168.1.5:9090" })).toBeTruthy();
  });
});
