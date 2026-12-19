import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { uploadFiles } from "@cadenza/app-transport";
import { readFiles } from "../../native/files";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { UploadSheet, type PendingUpload } from "./UploadSheet";
import { publishUpload } from "./uploads";

jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../../native/files", () => ({ readFiles: jest.fn() }));
jest.mock("./uploads", () => ({ ...jest.requireActual<object>("./uploads"), publishUpload: jest.fn() }));

const upload = jest.mocked(uploadFiles);
const read = jest.mocked(readFiles);
const publish = jest.mocked(publishUpload);

const PENDING: PendingUpload = {
  files: [
    { uri: "file:///a.pdf", name: "spec.pdf", type: "application/pdf", size: 2_400_000 },
    { uri: "file:///b.png", name: "shot.png", type: "image/png" },
  ],
};

function shellWith(ids: { id: string; name: string; signedIn: boolean }[], handlers: Parameters<typeof fakeClient>[0] = {}) {
  const clients = new Map(ids.map((s) => [s.id, fakeClient(handlers)]));
  const shell = fakeShell({
    sources: {
      list: ids.map((s) => ({ id: s.id, name: s.name, url: `https://${s.id}.test` })),
      conns: Object.fromEntries(ids.map((s) => [s.id, { source: { id: s.id }, signedIn: s.signedIn, client: clients.get(s.id) }])),
    } as never,
  });
  const client = (id: string) => {
    const c = clients.get(id);
    if (!c) throw new Error(`no source ${id}`);
    return c;
  };
  return { shell, client };
}

const props = () => ({ onClose: jest.fn(), onDone: jest.fn() });

beforeEach(() => {
  upload.mockReset();
  read.mockReset();
  publish.mockReset();
});

describe("UploadSheet", () => {
  it("lists the files and says only you can read them", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }]);
    await renderInApp(<UploadSheet pending={PENDING} {...props()} />, { shell });
    expect(screen.getByText("spec.pdf")).toBeTruthy();
    expect(screen.getByText(/^PDF · /)).toBeTruthy();
    expect(screen.getByText("shot.png")).toBeTruthy();
    expect(screen.getByText("PNG")).toBeTruthy();
    expect(screen.getByText(/Who can read them: only you/)).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
  });
  it("uploads to the one signed-in source, publishes and opens the new artifact", async () => {
    const { shell, client } = shellWith([{ id: "a", name: "Home", signedIn: true }]);
    const items = [{ data: new Blob(["x"]), name: "spec.pdf", type: "application/pdf" }];
    read.mockResolvedValue(items);
    const refs = [{ sha256: "s", size: 1, type: "application/pdf", name: "spec.pdf" }];
    upload.mockResolvedValue(refs);
    publish.mockResolvedValue({ artifact_id: "new1", rule: "owner", hidden: false });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(read).toHaveBeenCalledWith(PENDING.files);
    expect(upload).toHaveBeenCalledWith(client("a"), items, expect.anything());
    expect(publish).toHaveBeenCalledWith(
      client("a"),
      refs,
      "spec.pdf and 1 more",
      { rule: "owner", hidden: false },
      expect.stringMatching(/^phone-/),
    );
    expect(shell.toast).toHaveBeenCalledWith("Uploaded");
    expect(client("a").call).not.toHaveBeenCalled();
    expect(p.onDone).toHaveBeenCalledWith("a", "new1");
  });
  it("shows progress while uploading", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }]);
    read.mockResolvedValue([]);
    upload.mockImplementation(async (_c, _i, opts) => {
      opts?.onProgress?.(1, 2);
      return new Promise(() => undefined);
    });
    await renderInApp(<UploadSheet pending={PENDING} {...props()} />, { shell });
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(await screen.findByText("Uploading 1 of 2")).toBeTruthy();
    expect(screen.getByTestId("upload-done").props.accessibilityState).toEqual({ disabled: true, busy: true });
  });
  it("with several signed-in sources, picks where the files go", async () => {
    const { shell, client } = shellWith([
      { id: "a", name: "Home", signedIn: true },
      { id: "b", name: "Work", signedIn: true },
      { id: "c", name: "Old", signedIn: false },
    ]);
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "new2", rule: "owner", hidden: false });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    expect(screen.getByRole("radio", { name: "To: Home" }).props.accessibilityState.checked).toBe(true);
    expect(screen.queryByRole("radio", { name: "To: Old" })).toBeNull();
    await fireEvent.press(screen.getByRole("radio", { name: "To: Work" }));
    expect(screen.getByRole("radio", { name: "To: Work" }).props.accessibilityState.checked).toBe(true);
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(publish).toHaveBeenCalledWith(
      client("b"),
      [],
      "spec.pdf and 1 more",
      { rule: "owner", hidden: false },
      expect.stringMatching(/^phone-/),
    );
    expect(p.onDone).toHaveBeenCalledWith("b", "new2");
  });
  it("asks to sign in when no source is signed in", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: false }]);
    await renderInApp(<UploadSheet pending={PENDING} {...props()} />, { shell });
    expect(screen.getByText(/Sign in to a source first/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Upload" }).props.accessibilityState.disabled).toBe(true);
  });
  it("shows a failed upload and lets you try again", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }]);
    read.mockRejectedValue(new Error("File gone"));
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(await screen.findByText("File gone.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Upload" }).props.accessibilityState).toEqual({ disabled: false, busy: false });
    expect(p.onDone).not.toHaveBeenCalled();
  });
  it("names converted photos and uploads them with the files", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }]);
    const photo = { data: new Blob(["img"]), name: "photo-1.webp", type: "image/webp" };
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "n", rule: "owner", hidden: false });
    await renderInApp(<UploadSheet pending={{ files: [], photos: [photo] }} {...props()} />, { shell });
    expect(screen.getByText("photo-1.webp")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(upload).toHaveBeenCalledWith(expect.anything(), [photo], expect.anything());
    expect(publish).toHaveBeenCalledWith(
      expect.anything(),
      [],
      "photo-1.webp",
      { rule: "owner", hidden: false },
      expect.stringMatching(/^phone-/),
    );
  });
  it("sends a stable retry id so a failed answer does not create a second artifact", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }]);
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    const seen: string[] = [];
    const server = new Map<string, string>();
    publish.mockImplementation(async (_client, _files, _title, _audience, retryId) => {
      seen.push(retryId);
      if (!server.has(retryId)) {
        server.set(retryId, "new3");
        throw new Error("connection lost");
      }
      return { artifact_id: server.get(retryId)!, rule: "owner", hidden: false };
    });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(await screen.findByText("Connection lost.")).toBeTruthy();
    expect(p.onDone).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "new3"));
    expect(seen).toHaveLength(2);
    expect(seen[0]).toMatch(/^phone-/);
    expect(seen[1]).toBe(seen[0]);
    expect(server.size).toBe(1);
  });
  it("applies Only you separately and warns when an older server ignores the audience", async () => {
    const { shell, client } = shellWith([{ id: "a", name: "Home", signedIn: true }], { "artifact-access-set": () => ({}) });
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "old1" });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "old1"));
    expect(client("a").call).toHaveBeenCalledWith("artifact-access-set", {
      params: { id: "old1" },
      body: { rule: "owner", hidden: false },
    });
    expect(shell.toast).toHaveBeenCalledWith(expect.stringMatching(/older/));
  });
  it("says the upload exists when the Only you fallback fails", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }], {
      "artifact-access-set": () => {
        throw new Error("Forbidden");
      },
    });
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "old1" });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(screen.getByRole("button", { name: "Upload" }));
    expect(await screen.findByText("Uploaded, but Only you was not applied. Try again.")).toBeTruthy();
    expect(p.onDone).not.toHaveBeenCalled();
    expect(shell.toast).not.toHaveBeenCalled();
    expect(screen.getByTestId("upload-done").props.accessibilityState).toEqual({ disabled: false, busy: false });
  });
});
