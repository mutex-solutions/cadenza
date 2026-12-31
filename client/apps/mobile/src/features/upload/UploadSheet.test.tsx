import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { useState } from "react";
import { ApiError, uploadFiles, PlainError } from "@cadenza/app-transport";
import { readFiles } from "../../native/files";
import { fakeClient, fakeShell, inApp, renderInApp } from "../../test/artifact";
import { screenReaderProblems } from "../../test/a11y";
import { tap, withClock } from "../../test/tap";
import { ShellContext } from "../../app/shell";
import { UploadSheet, type PendingUpload } from "./UploadSheet";
import { ASK_AGAIN, placeOfSource } from "../../lib/newPlace";
import { placeAnswered, useSavedPlace } from "../../native/newPlace";
import { noteMocks } from "../../test/noteMocks";
import { notePrefs } from "../../native/notePrefs";
import { publishUpload } from "./uploads";

jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../../native/files", () => ({ readFiles: jest.fn() }));
jest.mock("../../native/newPlace", () => ({ useSavedPlace: jest.fn(), placeAnswered: jest.fn(async () => undefined) }));
jest.mock(
  "../../native/secureStore",
  () => jest.requireActual<typeof import("../../test/noteMocks")>("../../test/noteMocks").secureStoreModule,
);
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

const MACHINES = { machines: [{ id: "m1", name: "vm0", created_at: 0, last_seen_at: 0, sessions: 1 }] };

function shellWith(ids: { id: string; name: string; signedIn: boolean; url?: string }[], handlers: Parameters<typeof fakeClient>[0] = {}) {
  const clients = new Map(ids.map((s) => [s.id, fakeClient({ machines: () => MACHINES, ...handlers })]));
  const shell = fakeShell({
    sources: {
      list: ids.map((s) => ({ id: s.id, name: s.name, url: s.url ?? `https://${s.id}.test` })),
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
  noteMocks.reset();
  jest.mocked(placeAnswered).mockClear();
  jest.mocked(useSavedPlace).mockReturnValue("");
});

describe("UploadSheet", () => {
  const ONE = [{ id: "a", name: "Home", signedIn: true }];

  it("shows a long file name whole, beside a Remove button big enough to hit", async () => {
    const name = "quarterly-report-for-the-whole-team-final-version-2.pdf";
    const { shell } = shellWith(ONE);
    await renderInApp(
      <UploadSheet pending={{ files: [{ uri: "file:///a.pdf", name, type: "application/pdf", size: 1 }] }} {...props()} />,
      {
        shell,
      },
    );
    expect(screen.getByText(name).props.numberOfLines).toBeUndefined();
    expect(screen.getByRole("button", { name: `Remove ${name}` })).toHaveStyle({ width: 44, height: 44 });
  });
  it("the tile with a file's type grows with large text", async () => {
    const { shell } = shellWith(ONE);
    const file = { uri: "file:///a.pdf", name: "a.pdf", type: "application/pdf", size: 1 };
    await renderInApp(<UploadSheet pending={{ files: [file] }} {...props()} />, { shell });
    const tile = screen.getByText("PDF", { includeHiddenElements: true }).parent;
    expect(tile).toHaveStyle({ minWidth: 38, minHeight: 44 });
    expect(tile).not.toHaveStyle({ width: 38 });
    expect(tile).not.toHaveStyle({ height: 44 });
  });
  const REFS = [{ sha256: "s", size: 1, type: "application/pdf", name: "spec.pdf" }];

  const batch = (n: number) => ({
    files: Array.from({ length: n }, (_, i) => ({ uri: `file:///p${i + 1}.png`, name: `p${i + 1}.png`, type: "image/png" })),
  });

  it.each([19, 20, 21, 45])("only reads and sends the first twenty of %i pictures", async (n) => {
    const { shell } = shellWith(ONE);
    read.mockImplementation(async (files) => files.map((f) => ({ data: new Blob(["x"]), name: f.name, type: f.type })));
    upload.mockResolvedValue(REFS);
    publish.mockResolvedValue({ artifact_id: "new0", rule: "owner", hidden: true });
    const pending = batch(n);
    await renderInApp(<UploadSheet pending={pending} {...props()} />, { shell });
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(publish).toHaveBeenCalledTimes(1));
    expect(read.mock.calls.flatMap(([files]) => files)).toEqual(pending.files.slice(0, 20));
    expect(upload).toHaveBeenCalledTimes(Math.min(n, 20));
    if (n <= 20) expect(screen.queryByText(/you can attach up to/)).toBeNull();
    else
      expect(
        screen.getByText(
          n === 21
            ? "p21.png wasn't added: you can attach up to 20 files."
            : "p21.png, p22.png, p23.png, p24.png, p25.png and 20 more weren't added: you can attach up to 20 files.",
        ),
      ).toBeTruthy();
  });

  it("cancels a large pick without reading it or counting it against the next one", async () => {
    const { shell } = shellWith(ONE);
    const sheet = (pending: PendingUpload | null) => <UploadSheet pending={pending} {...props()} />;
    const view = await renderInApp(sheet(batch(21)), { shell });
    expect(screen.queryByText(/p21.png wasn't added/)).toBeTruthy();
    await view.rerender(inApp(sheet(null), { shell }));
    await view.rerender(inApp(sheet(batch(20)), { shell }));
    expect(screen.queryByText(/p21.png/)).toBeNull();
    expect(screen.getByText("Upload 20 files")).toBeTruthy();
    expect(read).not.toHaveBeenCalled();
    expect(upload).not.toHaveBeenCalled();
  });

  it("sends nothing while the sheet is open; Done uploads, with a progress bar on the file going up", async () => {
    const { shell, client } = shellWith(ONE);
    read.mockImplementation(async (files) => files.map((f) => ({ data: new Blob(["x"]), name: f.name, type: f.type })));
    let finish: (v: typeof REFS) => void = () => undefined;
    upload.mockImplementationOnce(() => new Promise((r) => (finish = r))).mockResolvedValue(REFS);
    publish.mockResolvedValue({ artifact_id: "new0", rule: "owner", hidden: true });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    expect(screen.getByText("Upload 2 files")).toBeTruthy();
    expect(screen.getByText("spec.pdf")).toBeTruthy();
    expect(screen.getByText(/^PDF · /)).toBeTruthy();
    expect(await screen.findByRole("radio", { name: "Agents on vm0" })).toBeTruthy();
    expect(read).not.toHaveBeenCalled();
    expect(upload).not.toHaveBeenCalled();
    expect(screen.queryByTestId("upload-progress")).toBeNull();
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(await screen.findByTestId("upload-progress")).toBeTruthy();
    expect(screen.getByText("Uploading 2 files")).toBeTruthy();
    expect(upload).toHaveBeenCalledWith(client("a"), [expect.objectContaining({ name: "spec.pdf" })], expect.anything());
    expect(publish).not.toHaveBeenCalled();
    finish(REFS);
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "new0"));
    expect(upload).toHaveBeenCalledTimes(2);
  });

  it("brings a file up again when the source says it isn't there, and the next Done does too", async () => {
    const { shell } = shellWith(ONE);
    read.mockImplementation(async (files) => files.map((f) => ({ data: new Blob(["x"]), name: f.name, type: f.type })));
    upload.mockResolvedValue(REFS);
    const missing = new ApiError("invalid", 'file "spec.pdf" (ca978112ca1b) is not uploaded', 400);
    publish.mockRejectedValueOnce(missing).mockRejectedValueOnce(missing);
    publish.mockResolvedValue({ artifact_id: "new0", rule: "owner", hidden: true });
    const p = props();
    await renderInApp(<UploadSheet pending={{ files: [PENDING.files[0]!] }} {...p} />, { shell });
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(await screen.findByText(/didn't reach the server's storage/)).toBeTruthy();
    expect(screen.queryByLabelText("spec.pdf uploaded")).toBeNull();
    expect(upload).toHaveBeenCalledTimes(2);
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "new0"));
    expect(upload).toHaveBeenCalledTimes(3);
  });

  it("closing the sheet before Done uploads nothing", async () => {
    const { shell, client } = shellWith([
      { id: "a", name: "Home", signedIn: true },
      { id: "b", name: "Work", signedIn: true },
    ]);
    const p = props();
    const view = await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    await screen.findByRole("radio", { name: "Agents on vm0" });
    await view.unmount();
    expect(read).not.toHaveBeenCalled();
    expect(upload).not.toHaveBeenCalled();
    expect(publish).not.toHaveBeenCalled();
    expect(client("a").call).not.toHaveBeenCalledWith("artifact-upload", expect.anything());
  });

  it("names several files as one upload, asks who can read them, and opens the new artifact", async () => {
    const { shell, client } = shellWith(ONE);
    read.mockResolvedValue([]);
    upload.mockResolvedValue(REFS);
    publish.mockResolvedValue({ artifact_id: "new1", rule: "machine", machine_id: "m1", hidden: false });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    expect(screen.getByLabelText("Name").props.value).toBe("spec.pdf and 1 more");
    await fireEvent.changeText(screen.getByLabelText("Name"), "Launch files");
    expect(screen.getByRole("radio", { name: "Only you" })).toBeChecked();
    await fireEvent.press(await screen.findByRole("radio", { name: "Agents on vm0" }));
    await waitFor(() => expect(screen.getByTestId("upload-done")).not.toBeDisabled());
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "new1"));
    expect(publish).toHaveBeenCalledWith(
      client("a"),
      [...REFS, ...REFS],
      "Launch files",
      { rule: "machine", machine_id: "m1", hidden: false },
      expect.stringMatching(/^phone-/),
    );
    expect(shell.toast).toHaveBeenCalledWith("2 files added as one upload");
  });

  it("refuses a secret's name and a file over the limit, in plain words, and uploads the rest", async () => {
    const { shell } = shellWith(ONE);
    read.mockResolvedValue([]);
    upload.mockResolvedValue(REFS);
    const pending: PendingUpload = {
      files: [
        { uri: "file:///k", name: "id_ed25519", type: "application/octet-stream", size: 400 },
        { uri: "file:///big", name: "huge.pdf", type: "application/pdf", size: 90 * 1024 * 1024 },
        { uri: "file:///ok", name: "notes.pdf", type: "application/pdf", size: 1000 },
      ],
    };
    await renderInApp(<UploadSheet pending={pending} {...props()} />, { shell });
    expect(screen.getByText("Looks like a secret (id_ed25519). Not uploaded.")).toBeTruthy();
    expect(screen.getByText("Over 25 MB, the limit for this kind of file. Not uploaded.")).toBeTruthy();
    publish.mockResolvedValue({ artifact_id: "n", rule: "owner", hidden: true });
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(upload).toHaveBeenCalledTimes(1));
    expect(read).toHaveBeenCalledWith([pending.files[2]!], expect.any(Function));
    expect(screen.getByText("Upload 1 file")).toBeTruthy();
    expect(screen.getByText("Who can read it")).toBeTruthy();
  });

  it("names one file too, and uses the typed name", async () => {
    const { shell, client } = shellWith(ONE);
    read.mockResolvedValue([]);
    upload.mockResolvedValue(REFS);
    publish.mockResolvedValue({ artifact_id: "n1", rule: "owner", hidden: true });
    const p = props();
    const pending = { files: [{ uri: "file:///a.pdf", name: "scan0001.pdf", type: "application/pdf", size: 10 }] };
    await renderInApp(<UploadSheet pending={pending} {...p} />, { shell });
    expect(screen.getByLabelText("Name").props.value).toBe("scan0001.pdf");
    expect(screen.queryByText(/become one upload/)).toBeNull();
    await fireEvent.changeText(screen.getByLabelText("Name"), "Lease, signed");
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "n1"));
    expect(publish).toHaveBeenCalledWith(client("a"), REFS, "Lease, signed", expect.anything(), expect.any(String));
  });

  it("titles a picture without its ending: a photo from Files is no JPG any more", async () => {
    const { shell } = shellWith(ONE);
    const pending: PendingUpload = {
      files: [{ uri: "file:///i", name: "IMG_0005.JPG", type: "image/jpeg", size: 9, photo: true }],
    };
    await renderInApp(<UploadSheet pending={pending} {...props()} />, { shell });
    expect(screen.getByLabelText("Name").props.value).toBe("IMG_0005");
  });

  it("marks a file with the word its line says", async () => {
    const { shell } = shellWith(ONE);
    const pending: PendingUpload = {
      files: [
        { uri: "file:///r", name: "report.2026", type: "application/octet-stream", size: 12 },
        { uri: "file:///m", name: "notes.markdown", type: "text/plain", size: 12 },
      ],
    };
    await renderInApp(<UploadSheet pending={pending} {...props()} />, { shell });
    expect(screen.getByText("FILE", { includeHiddenElements: true })).toBeTruthy();
    expect(screen.getByText("File · 12 B")).toBeTruthy();
    expect(screen.getByText("MARK", { includeHiddenElements: true })).toBeTruthy();
  });

  it("takes a file off the list; the name follows the files left, and the last one closes the sheet", async () => {
    const { shell } = shellWith(ONE);
    const p = props();
    const pending: PendingUpload = {
      files: [
        { uri: "file:///e", name: "prod.env", type: "application/octet-stream", size: 9 },
        { uri: "file:///n", name: "note.txt", type: "text/plain", size: 5 },
        { uri: "file:///s", name: "spec.pdf", type: "application/pdf", size: 5 },
      ],
    };
    await renderInApp(<UploadSheet pending={pending} {...p} />, { shell });
    expect(screen.getByText("Looks like a secret (prod.env). Not uploaded.")).toBeTruthy();
    expect(screen.queryByLabelText(/^prod.env uploaded/)).toBeNull();
    expect(screen.getByLabelText("Name").props.value).toBe("note.txt and 1 more");
    await fireEvent.press(screen.getByRole("button", { name: "Remove prod.env" }));
    expect(screen.queryByText("prod.env")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Remove note.txt" }));
    expect(screen.getByLabelText("Name").props.value).toBe("spec.pdf");
    await fireEvent.press(screen.getByRole("button", { name: "Remove spec.pdf" }));
    expect(p.onClose).toHaveBeenCalled();
    expect(upload).not.toHaveBeenCalled();
  });

  it("takes one file off the list on a double tap, not the one that moves up too", () =>
    withClock(async (later) => {
      const { shell } = shellWith(ONE);
      const p = props();
      await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
      later(1000);
      await tap(screen.getByRole("button", { name: "Remove spec.pdf" }));
      later(200);
      await tap(screen.getByRole("button", { name: "Remove shot.png" }));
      // Without a file left the sheet closes.
      expect(p.onClose).not.toHaveBeenCalled();
    }));

  it("marks a file the source refuses, never as uploaded, and still uploads the rest", async () => {
    const { shell, client } = shellWith(ONE);
    read.mockImplementation(async (files) => files.map((f) => ({ data: new Blob(["x"]), name: f.name, type: f.type })));
    upload.mockImplementation(async (_c, items) => {
      if (items[0]?.name === "deploy.cfg") {
        throw new ApiError("invalid", "deploy.cfg looks like a secrets file; Cadenza does not store it", 400, "leave it out");
      }
      return REFS;
    });
    publish.mockResolvedValue({ artifact_id: "n2", rule: "owner", hidden: true });
    const p = props();
    const pending: PendingUpload = {
      files: [
        { uri: "file:///d", name: "deploy.cfg", type: "application/octet-stream", size: 9 },
        { uri: "file:///n", name: "note.txt", type: "text/plain", size: 5 },
      ],
    };
    await renderInApp(<UploadSheet pending={pending} {...p} />, { shell });
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "n2"));
    expect(publish).toHaveBeenCalledWith(client("a"), REFS, "note.txt", expect.anything(), expect.any(String));
    expect(shell.toast).toHaveBeenCalledWith("File added. Not uploaded: deploy.cfg");
    expect(screen.getByText("deploy.cfg looks like a secrets file; Cadenza does not store it. Not uploaded.")).toBeTruthy();
    expect(screen.queryByLabelText(/^deploy.cfg uploaded/)).toBeNull();
    expect(screen.getByLabelText(/^note.txt uploaded/)).toBeTruthy();
    expect(screen.getByTestId("upload-done").props.accessibilityState).toMatchObject({ disabled: false, busy: false });
  });

  it("adds nothing when the source refuses the only file, and Done is not left busy", async () => {
    const { shell } = shellWith(ONE);
    read.mockResolvedValue([]);
    upload.mockRejectedValue(new ApiError("invalid", "deploy.cfg looks like a secrets file; Cadenza does not store it", 400));
    const p = props();
    const pending = { files: [{ uri: "file:///d", name: "deploy.cfg", type: "application/octet-stream", size: 9 }] };
    await renderInApp(<UploadSheet pending={pending} {...p} />, { shell });
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(await screen.findByText("Nothing here can be uploaded.")).toBeTruthy();
    expect(screen.getByTestId("upload-done")).toHaveTextContent("Close");
    expect(publish).not.toHaveBeenCalled();
    expect(shell.toast).not.toHaveBeenCalled();
  });

  it("titles a camera photo by its time, not its file name (QA F9)", async () => {
    const { shell, client } = shellWith(ONE);
    upload.mockResolvedValue(REFS);
    publish.mockResolvedValue({ artifact_id: "new1", rule: "owner", hidden: true });
    const photo = { data: new Blob(["x"]), name: "photo-1797739725131-1.webp", type: "image/webp" };
    const p = props();
    await renderInApp(<UploadSheet pending={{ files: [], photos: [photo], title: "Photo, 20 Dec 14:05" }} {...p} />, { shell });
    await waitFor(() => expect(screen.getByTestId("upload-done")).not.toBeDisabled());
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalled());
    expect(publish).toHaveBeenCalledWith(client("a"), REFS, "Photo, 20 Dec 14:05", expect.anything(), expect.any(String));
  });

  it("checks a photo's size after it shrinks to WebP, not before", async () => {
    const { shell } = shellWith(ONE);
    read.mockResolvedValue([]);
    upload.mockResolvedValue(REFS);
    const pending = { files: [{ uri: "file:///p", name: "pano.png", type: "image/png", size: 60 * 1024 * 1024, photo: true }] };
    publish.mockResolvedValue({ artifact_id: "n", rule: "owner", hidden: true });
    await renderInApp(<UploadSheet pending={pending} {...props()} />, { shell });
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(read).toHaveBeenCalledWith([pending.files[0]!], expect.any(Function)));
    expect(screen.queryByText(/Over 25 MB/)).toBeNull();
  });

  it("asks the account the files go to whether a PNG stays sharp", async () => {
    const { shell, client } = shellWith([
      { id: "a", name: "Home", signedIn: true },
      { id: "b", name: "Work", signedIn: true },
    ]);
    read.mockImplementation(async (_files, sharp) => (await sharp(), []));
    upload.mockResolvedValue(REFS);
    publish.mockResolvedValue({ artifact_id: "n", rule: "owner", hidden: true });
    const p = props();
    await renderInApp(<UploadSheet pending={{ files: [{ uri: "file:///p", name: "a.png", type: "image/png", photo: true }] }} {...p} />, {
      shell,
    });
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalled());
    expect(client("b").call).toHaveBeenCalledWith("pictures", expect.anything());
    expect(client("a").call).not.toHaveBeenCalledWith("pictures", expect.anything());
  });

  it("offers only Close when nothing can be uploaded", async () => {
    const { shell } = shellWith(ONE);
    const p = props();
    const pending = { files: [{ uri: "file:///e", name: ".env", type: "application/octet-stream", size: 10 }] };
    await renderInApp(<UploadSheet pending={pending} {...p} />, { shell });
    expect(screen.getByText("Nothing here can be uploaded.")).toBeTruthy();
    expect(screen.getByTestId("upload-done")).toHaveTextContent("Close");
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(p.onClose).toHaveBeenCalled();
    expect(upload).not.toHaveBeenCalled();
  });

  it("with several signed-in sources, sends the files only to the one picked", async () => {
    const { shell, client } = shellWith([
      { id: "a", name: "Home", signedIn: true },
      { id: "b", name: "Work", signedIn: true },
      { id: "c", name: "Old", signedIn: false },
    ]);
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "new2", rule: "owner", hidden: true });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    expect(screen.queryByRole("radio", { name: "Old" })).toBeNull();
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    await screen.findByRole("radio", { name: "Agents on vm0" });
    expect(upload).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("b", "new2"));
    // Every byte went to Work, the source chosen; Home, the first one, got nothing.
    expect(upload).toHaveBeenCalledTimes(2);
    for (const call of upload.mock.calls) expect(call[0]).toBe(client("b"));
    expect(upload).not.toHaveBeenCalledWith(client("a"), expect.anything(), expect.anything());
    expect(publish).toHaveBeenCalledWith(client("b"), [], "spec.pdf and 1 more", { rule: "owner", hidden: true }, expect.anything());
  });

  it("tries a file one source refused again when the files are to go to another source", async () => {
    const { shell, client } = shellWith([
      { id: "a", name: "Home", signedIn: true },
      { id: "b", name: "Work", signedIn: true },
    ]);
    read.mockImplementation(async (files) => files.map((f) => ({ data: new Blob(["x"]), name: f.name, type: f.type })));
    upload.mockImplementation(async (c) => {
      if (c === client("a")) throw new ApiError("invalid", "Home takes no drawings", 400);
      return REFS;
    });
    publish.mockResolvedValue({ artifact_id: "n7", rule: "owner", hidden: true });
    const p = props();
    const pending = { files: [{ uri: "file:///d", name: "plan.dwg", type: "application/octet-stream", size: 9 }] };
    await renderInApp(<UploadSheet pending={pending} {...p} />, { shell });
    await fireEvent.press(screen.getByRole("radio", { name: "Home" }));
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(await screen.findByText("Home takes no drawings. Not uploaded.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    await waitFor(() => expect(screen.queryByText("Home takes no drawings. Not uploaded.")).toBeNull());
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("b", "n7"));
    expect(publish).toHaveBeenCalledWith(client("b"), REFS, "plan.dwg", expect.anything(), expect.any(String));
  });

  it("keeps a refusal that is the app's own rule whichever source is picked", async () => {
    const { shell } = shellWith([
      { id: "a", name: "Home", signedIn: true },
      { id: "b", name: "Work", signedIn: true },
    ]);
    const pending = { files: [{ uri: "file:///e", name: ".env", type: "text/plain", size: 9 }] };
    await renderInApp(<UploadSheet pending={pending} {...props()} />, { shell });
    expect(screen.getByText("Looks like a secret (.env). Not uploaded.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    await waitFor(() => expect(screen.getByRole("radio", { name: "Work" })).toBeChecked());
    expect(screen.getByText("Looks like a secret (.env). Not uploaded.")).toBeTruthy();
    expect(upload).not.toHaveBeenCalled();
  });

  it("takes an uploaded file off the list after the upload could not be finished", async () => {
    const { shell, client } = shellWith(ONE);
    read.mockImplementation(async (files) => files.map((f) => ({ data: new Blob(["x"]), name: f.name, type: f.type })));
    upload.mockImplementation(async (_c, items) => [
      { sha256: items[0]?.name ?? "", size: 1, type: "text/plain", name: items[0]?.name ?? "" },
    ]);
    publish.mockRejectedValueOnce(new PlainError("Too many files")).mockResolvedValue({ artifact_id: "n8", rule: "owner", hidden: true });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(await screen.findByText("Too many files.")).toBeTruthy();
    expect(screen.getByLabelText(/^shot.png uploaded/)).toBeTruthy();
    await fireEvent.press(screen.getByLabelText("Remove shot.png"));
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "n8"));
    expect(upload).toHaveBeenCalledTimes(2);
    expect(publish).toHaveBeenLastCalledWith(
      client("a"),
      [{ sha256: "spec.pdf", size: 1, type: "text/plain", name: "spec.pdf" }],
      "spec.pdf",
      expect.anything(),
      expect.any(String),
    );
  });

  it("tells two sources with the same name apart by their address", async () => {
    const { shell } = shellWith([
      { id: "192.168.1.5:8080", name: "Cadenza", signedIn: true, url: "http://192.168.1.5:8080" },
      { id: "192.168.1.5:9090", name: "Cadenza", signedIn: true, url: "http://192.168.1.5:9090" },
    ]);
    await renderInApp(<UploadSheet pending={PENDING} {...props()} />, { shell });
    expect(screen.getByRole("radio", { name: "Cadenza, 192.168.1.5:8080" })).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Cadenza, 192.168.1.5:9090" })).toBeTruthy();
  });

  it("picks a source once one signs in after the sheet opened (a share into a cold app)", async () => {
    const before = shellWith([{ id: "a", name: "Home", signedIn: false }]).shell;
    const after = shellWith([{ id: "a", name: "Home", signedIn: true }]).shell;
    let signIn = () => undefined as void;
    function Harness() {
      const [shell, setShell] = useState(before);
      signIn = () => setShell(after);
      return (
        <ShellContext.Provider value={shell}>
          <UploadSheet pending={PENDING} {...props()} />
        </ShellContext.Provider>
      );
    }
    await renderInApp(<Harness />, { shell: before });
    expect(screen.getByText(/Sign in to a source first/)).toBeTruthy();
    await act(async () => signIn());
    await waitFor(() => expect(screen.queryByText(/Sign in to a source first/)).toBeNull());
    expect(screen.getByTestId("upload-done")).not.toBeDisabled();
  });

  it.each(["the default", "picked for this one"])(
    "asks again, never taking another, when the source %s signs out while the sheet is open",
    async (how) => {
      const both = (a: boolean) =>
        shellWith([
          { id: "a", name: "Home", signedIn: a },
          { id: "b", name: "Work", signedIn: true },
        ]);
      const before = both(true);
      const after = both(false);
      let signOut = () => undefined as void;
      const p = props();
      function Harness() {
        const [shell, setShell] = useState(before.shell);
        signOut = () => setShell(after.shell);
        return (
          <ShellContext.Provider value={shell}>
            <UploadSheet pending={PENDING} {...p} />
          </ShellContext.Provider>
        );
      }
      read.mockResolvedValue([]);
      upload.mockResolvedValue(REFS);
      publish.mockResolvedValue({ artifact_id: "new9", rule: "owner", hidden: true });
      if (how === "the default") jest.mocked(useSavedPlace).mockReturnValue(placeOfSource("a"));
      await renderInApp(<Harness />, { shell: before.shell });
      if (how !== "the default") await fireEvent.press(screen.getByRole("radio", { name: "Home" }));
      expect(screen.getByRole("radio", { name: "Home" })).toBeChecked();
      await act(async () => signOut());
      expect(screen.getByRole("radio", { name: "Work" })).not.toBeChecked();
      expect(screen.getByTestId("upload-done")).toBeDisabled();
      await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
      await fireEvent.press(screen.getByTestId("upload-done"));
      await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("b", "new9"));
      expect(upload).toHaveBeenCalledWith(after.client("b"), expect.anything(), expect.anything());
    },
  );

  it("offers every CLI paired with the source, and sends the one picked", async () => {
    const machine = (id: string, name: string) => ({ id, name, created_at: 0, last_seen_at: 0, sessions: 0 });
    const { shell } = shellWith(ONE, { machines: () => ({ machines: [machine("m1", "vm0"), machine("m2", "studio-mac")] }) });
    read.mockResolvedValue([]);
    upload.mockResolvedValue(REFS);
    publish.mockResolvedValue({ artifact_id: "n", rule: "machine", machine_id: "m2", hidden: false });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(await screen.findByRole("radio", { name: "Agents on studio-mac" }));
    expect(screen.getByRole("radio", { name: "Agents on studio-mac" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "Agents on vm0" })).not.toBeChecked();
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalled());
    const audience = { rule: "machine" as const, machine_id: "m2", hidden: false };
    expect(publish).toHaveBeenCalledWith(expect.anything(), expect.anything(), expect.anything(), audience, expect.anything());
  });

  it("goes back to only you when the files go to a source the picked CLI isn't paired with", async () => {
    const { shell, client } = shellWith([
      { id: "a", name: "Home", signedIn: true },
      { id: "b", name: "Work", signedIn: true },
    ]);
    const work = { machines: [{ id: "m9", name: "work-pc", created_at: 0, last_seen_at: 0, sessions: 0 }] };
    client("b").call.mockImplementation(async () => work);
    jest.mocked(useSavedPlace).mockReturnValue(placeOfSource("a"));
    await renderInApp(<UploadSheet pending={PENDING} {...props()} />, { shell });
    await fireEvent.press(await screen.findByRole("radio", { name: "Agents on vm0" }));
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    expect(await screen.findByRole("radio", { name: "Agents on work-pc" })).not.toBeChecked();
    expect(screen.getByRole("radio", { name: "Only you" })).toBeChecked();
  });

  it("asks to sign in when no source is signed in", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: false }]);
    await renderInApp(<UploadSheet pending={PENDING} {...props()} />, { shell });
    expect(screen.getByText(/Sign in to a source first/)).toBeTruthy();
    expect(screen.getByTestId("upload-done")).toBeDisabled();
  });

  it("shows a failed upload and lets you try again with Done", async () => {
    const { shell } = shellWith(ONE);
    read.mockRejectedValueOnce(new PlainError("File gone")).mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "new4", rule: "owner", hidden: true });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(await screen.findByText("File gone.")).toBeTruthy();
    expect(publish).not.toHaveBeenCalled();
    await waitFor(() => expect(screen.getByTestId("upload-done")).not.toBeDisabled());
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "new4"));
  });

  it("uploads converted photos as they are", async () => {
    const { shell } = shellWith(ONE);
    const photo = { data: new Blob(["img"]), name: "photo-1.webp", type: "image/webp" };
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "n", rule: "owner", hidden: true });
    const p = props();
    await renderInApp(<UploadSheet pending={{ files: [], photos: [photo] }} {...p} />, { shell });
    expect(screen.getByText("photo-1.webp")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("File added"));
    expect(upload).toHaveBeenCalledWith(expect.anything(), [photo], expect.anything());
    expect(read).not.toHaveBeenCalled();
  });

  it("sends a stable retry id so a failed answer does not create a second artifact", async () => {
    const { shell } = shellWith(ONE);
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    const seen: string[] = [];
    publish.mockImplementation(async (_c, _f, _t, _a, retryId) => {
      seen.push(retryId);
      if (seen.length === 1) throw new PlainError("connection lost");
      return { artifact_id: "new3", rule: "owner", hidden: true };
    });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await waitFor(() => expect(screen.getByTestId("upload-done")).not.toBeDisabled());
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(await screen.findByText("Connection lost.")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "new3"));
    expect(seen[1]).toBe(seen[0]);
    expect(upload).toHaveBeenCalledTimes(2);
  });

  it("applies the audience separately when an older server ignores it", async () => {
    const { shell, client } = shellWith(ONE, { "artifact-access-set": () => ({}) });
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "old1" });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await waitFor(() => expect(screen.getByTestId("upload-done")).not.toBeDisabled());
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "old1"));
    expect(client("a").call).toHaveBeenCalledWith("artifact-access-set", {
      params: { id: "old1" },
      body: { rule: "owner", hidden: true },
    });
  });

  it("says the upload exists when applying the audience fails", async () => {
    const { shell } = shellWith(ONE, {
      "artifact-access-set": () => {
        throw new PlainError("Forbidden");
      },
    });
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "old2" });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await waitFor(() => expect(screen.getByTestId("upload-done")).not.toBeDisabled());
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(await screen.findByText(/Uploaded, but who can read it was not applied/)).toBeTruthy();
    expect(p.onDone).not.toHaveBeenCalled();
  });

  it("asks for the computers again when they didn't load, and says so meanwhile", async () => {
    jest.useFakeTimers();
    try {
      let up = false;
      const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }], {
        machines: () => {
          if (!up) throw new ApiError("offline", "Can't reach", 0);
          return MACHINES;
        },
      });
      await renderInApp(<UploadSheet pending={PENDING} onClose={jest.fn()} onDone={jest.fn()} />, { shell });
      await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
      expect(screen.getByText("Couldn't list your computers. Trying again…")).toBeTruthy();
      up = true;
      await act(async () => void (await jest.advanceTimersByTimeAsync(2000)));
      expect(screen.getByText("Agents on vm0")).toBeTruthy();
      expect(screen.queryByTestId("upload-no-machines")).toBeNull();
    } finally {
      jest.useRealTimers();
    }
  });

  it("shows a shared file that couldn't be read with the reason, and uploads nothing of it", async () => {
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }]);
    const file = { uri: "", name: "Kế hoạch.md", type: "application/octet-stream", problem: "Couldn't be read. Not uploaded." };
    await renderInApp(<UploadSheet pending={{ files: [file] }} onClose={jest.fn()} onDone={jest.fn()} />, { shell });
    expect(screen.getByText("Couldn't be read. Not uploaded.")).toBeTruthy();
    expect(screen.getByText("Nothing here can be uploaded.")).toBeTruthy();
  });
});

describe("where an upload goes", () => {
  const TWO = [
    { id: "a", name: "Home", signedIn: true },
    { id: "b", name: "Work", signedIn: true },
  ];
  async function open(saved: string | undefined, sources = TWO) {
    jest.mocked(useSavedPlace).mockReturnValue(saved);
    read.mockResolvedValue([]);
    upload.mockResolvedValue([]);
    publish.mockResolvedValue({ artifact_id: "n", rule: "owner", hidden: true });
    const { shell } = shellWith(sources);
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    return p;
  }
  const done = () => fireEvent.press(screen.getByTestId("upload-done"));

  it("is asked, with nothing picked, and asked again next time without the tick", async () => {
    const p = await open("");
    for (const name of ["Home", "Work"]) expect(screen.getByRole("radio", { name })).not.toBeChecked();
    expect(screen.getByText("Choose where it goes first.")).toBeTruthy();
    expect(screen.getByTestId("upload-done")).toBeDisabled();
    expect(screen.getByRole("checkbox", { name: "Don't ask again" })).not.toBeChecked();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    expect(screen.queryByText("Choose where it goes first.")).toBeNull();
    await done();
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("b", "n"));
    expect(placeAnswered).toHaveBeenCalledWith("b", false);
  });

  it("is kept with the tick, once the upload is there", async () => {
    const p = await open("");
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    await fireEvent.press(screen.getByRole("checkbox", { name: "Don't ask again" }));
    expect(placeAnswered).not.toHaveBeenCalled();
    await done();
    await waitFor(() => expect(p.onDone).toHaveBeenCalled());
    expect(placeAnswered).toHaveBeenCalledWith("b", true);
  });

  it("starts at the default, and changing it is for this upload only", async () => {
    const p = await open(placeOfSource("b"));
    expect(screen.getByRole("radio", { name: "Work" })).toBeChecked();
    expect(screen.queryByRole("checkbox")).toBeNull();
    await fireEvent.press(screen.getByRole("radio", { name: "Home" }));
    await done();
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "n"));
    expect(placeAnswered).not.toHaveBeenCalled();
  });

  it.each([
    { gone: "removed", saved: ASK_AGAIN, others: [] },
    { gone: "signed out", saved: placeOfSource("a"), others: [{ id: "a", name: "Home", signedIn: false }] },
  ])("is asked when the default is $gone, and the tick can still be changed after choosing the one left", async ({ saved, others }) => {
    const p = await open(saved, [...others, { id: "b", name: "Work", signedIn: true }]);
    expect(screen.getByTestId("upload-done")).toBeDisabled();
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    const tick = () => fireEvent.press(screen.getByRole("checkbox", { name: "Don't ask again" }));
    await tick();
    expect(screen.getByRole("checkbox")).toBeChecked();
    await tick();
    await done();
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("b", "n"));
    expect(placeAnswered).toHaveBeenCalledWith("b", false);
  });

  it("is shown, not asked, with one source", async () => {
    await open("", [{ id: "a", name: "Home", signedIn: true }]);
    expect(screen.getByText("To Home")).toBeTruthy();
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(screen.getByTestId("upload-done")).not.toBeDisabled();
  });

  it("waits until the phone has read the choice", async () => {
    await open(undefined);
    expect(screen.queryByRole("radio", { name: "Home" })).toBeNull();
    expect(screen.getByTestId("upload-done")).toBeDisabled();
  });
});

// What each choice says, and what is stored for it: "New notes" in Settings is about notes and changes none of it. Files
// that another app shares into Cadenza and photos come to this same sheet.
describe.each(["owner", "level"] as const)("an upload with New notes on %s", (start) => {
  it.each([
    ["Only you", { rule: "owner", hidden: true }],
    ["Agents on vm0", { rule: "machine", machine_id: "m1", hidden: false }],
    ["All my agents", { rule: "agents", hidden: false }],
  ])("%s is just that", async (label, audience) => {
    await notePrefs.setStart(start);
    const { shell } = shellWith([{ id: "a", name: "Home", signedIn: true }]);
    read.mockImplementation(async (files) => files.map((f) => ({ data: new Blob(["x"]), name: f.name, type: f.type })));
    upload.mockResolvedValue([{ sha256: "s", size: 1, type: "application/pdf", name: "spec.pdf" }]);
    publish.mockResolvedValue({ artifact_id: "new0", ...audience });
    const p = props();
    await renderInApp(<UploadSheet pending={PENDING} {...p} />, { shell });
    await fireEvent.press(await screen.findByRole("radio", { name: label }));
    await fireEvent.press(screen.getByTestId("upload-done"));
    await waitFor(() => expect(p.onDone).toHaveBeenCalledWith("a", "new0"));
    expect(publish.mock.calls[0]?.[3]).toEqual(audience);
  });
});

describe("the source the files go to while the sheet is open", () => {
  /** The sheet with these signed in; the same files each time. */
  const withSources = (...names: string[]) => {
    const { shell } = shellWith(names.map((name) => ({ id: name, name, signedIn: true })));
    return [<UploadSheet key="up" pending={PENDING} {...props()} />, { shell }] as const;
  };
  const nothingGoes = async () => {
    expect(screen.getByText("Choose where it goes first.")).toBeTruthy();
    expect(screen.getByTestId("upload-done")).toBeDisabled();
    await fireEvent.press(screen.getByTestId("upload-done"));
    expect(read).not.toHaveBeenCalled();
    expect(upload).not.toHaveBeenCalled();
  };

  it("is asked for again after the one picked signed out, also when it is back", async () => {
    const view = await renderInApp(...withSources("Home", "Studio"));
    await fireEvent.press(screen.getByRole("radio", { name: "Studio" }));
    await view.rerender(inApp(...withSources("Home")));
    expect(screen.getByRole("radio", { name: "Home" })).not.toBeChecked();
    await view.rerender(inApp(...withSources("Home", "Studio")));
    expect(screen.getByRole("radio", { name: "Studio" })).not.toBeChecked();
    await nothingGoes();
  });

  it.each([
    ["the default", placeOfSource("Studio"), ["Home", "Studio"]],
    ["the only one", "", ["Studio"]],
  ])("is asked for again after %s signed out, also when it is back", async (_, saved, there) => {
    jest.mocked(useSavedPlace).mockReturnValue(saved);
    const view = await renderInApp(...withSources(...there));
    expect(screen.getByTestId("upload-done")).toBeEnabled();
    await view.rerender(inApp(...withSources("Home")));
    await nothingGoes();
    await view.rerender(inApp(...withSources(...there)));
    expect(screen.getByRole("radio", { name: "Studio" })).not.toBeChecked();
    await nothingGoes();
  });

  it("is not the one left when none was picked yet", async () => {
    const view = await renderInApp(...withSources("Home", "Studio"));
    await view.rerender(inApp(...withSources("Home")));
    expect(screen.getByRole("radio", { name: "Home" })).not.toBeChecked();
    await nothingGoes();
  });

  it("stays the only one there was when another comes before it", async () => {
    const view = await renderInApp(...withSources("Studio"));
    await view.rerender(inApp(...withSources("Home", "Studio")));
    expect(screen.getByRole("radio", { name: "Studio" })).toBeChecked();
    expect(screen.getByTestId("upload-done")).toBeEnabled();
  });
});

it("identifies the sole signed-in upload destination when another has the same name", async () => {
  const { shell } = shellWith([
    { id: "old", name: "Home", signedIn: true, url: "https://now.test:9090" },
    { id: "other", name: "Home", signedIn: false },
  ]);
  await renderInApp(<UploadSheet pending={PENDING} {...props()} />, { shell });
  expect(screen.getByTestId("upload-to")).toHaveTextContent("To Home (now.test:9090)");
});

it("tells a destination apart from a signed-out source of the same name", async () => {
  const { shell } = shellWith([
    { id: "old", name: "Home", signedIn: true, url: "https://now.test:9090" },
    { id: "work", name: "Work", signedIn: true },
    { id: "other", name: "Home", signedIn: false },
  ]);
  await renderInApp(<UploadSheet pending={PENDING} {...props()} />, { shell });
  expect(await screen.findByRole("radio", { name: "Home, now.test:9090" })).toBeTruthy();
});
