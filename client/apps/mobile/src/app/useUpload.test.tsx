import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { useState } from "react";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError, uploadFiles } from "@cadenza/app-transport";
import { readFiles } from "../native/files";
import { fakeClient, fakeShell, renderInApp } from "../test/artifact";
import { noteMocks } from "../test/noteMocks";
import { CACHE, GROUP, sharedFilesOn, sharedFolder } from "../test/sharedFolder";
import { UploadSheet, type PendingUpload } from "../features/upload/UploadSheet";
import { publishUpload } from "../features/upload/uploads";
import { useUpload } from "./useUpload";

/** What the hook and the sheet use: a test chooses the system. */
let mockFiles: ReturnType<typeof sharedFilesOn>;
jest.mock("../native/sharedFiles", () => ({
  get sharedFiles() {
    return mockFiles;
  },
}));
jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../native/files", () => ({ readFiles: jest.fn(async () => []) }));
jest.mock("../native/newPlace", () => ({ useSavedPlace: () => "", placeAnswered: jest.fn() }));
jest.mock("../features/upload/uploads", () => ({ ...jest.requireActual<object>("../features/upload/uploads"), publishUpload: jest.fn() }));

const COPY = `${GROUP}/0F8FAD5B-D9CB-469F-A165-708677289501.pdf`;
const OTHER = `${GROUP}/0F8FAD5B-D9CB-469F-A165-708677289502.pdf`;
/** A share of one file; each call is another hand-over. */
const share = (path: string, name = "a.pdf"): PendingUpload => ({
  files: [{ uri: `file://${path.replace("/var/", "/private/var/")}`, name, type: "application/pdf", size: 3 }],
});
const settled = () => act(() => new Promise<void>((r) => setImmediate(r)));

let setUpload: (u: PendingUpload | null) => void;
let remake: () => void;
/** The sheet as the app shows it. Its screen can be made anew while the app keeps what is in it. */
function Sheet({ onDone }: { onDone: () => void }) {
  const uploads = useUpload();
  const [screenNo, setScreenNo] = useState(0);
  setUpload = uploads.setUpload;
  remake = () => setScreenNo((n) => n + 1);
  return (
    <UploadSheet
      key={screenNo}
      pending={uploads.upload}
      onClose={() => setUpload(null)}
      onDone={() => {
        if (uploads.upload && uploads.endUpload(uploads.upload)) onDone();
      }}
    />
  );
}

async function open(path = COPY) {
  const client = fakeClient({ machines: () => ({ machines: [] }) });
  const shell = fakeShell({
    sources: {
      list: [{ id: "a", name: "Home", url: "https://a.test" }],
      conns: { a: { source: { id: "a" }, signedIn: true, client } },
    } as never,
  });
  const onDone = jest.fn();
  await renderInApp(<Sheet onDone={onDone} />, { shell });
  await act(async () => setUpload(share(path)));
  return onDone;
}
const done = () => fireEvent.press(screen.getByTestId("upload-done"));

beforeEach(() => {
  noteMocks.reset();
  jest.mocked(readFiles).mockClear();
  mockFiles = sharedFilesOn("ios");
  sharedFolder.reset(COPY, OTHER);
  jest.mocked(uploadFiles).mockReset().mockResolvedValue([]);
  jest.mocked(publishUpload).mockReset().mockResolvedValue({ artifact_id: "n1", rule: "owner", hidden: true });
});

it("a shared file stays after a failed upload, and goes once the server has it", async () => {
  const onDone = await open();
  jest.mocked(publishUpload).mockRejectedValueOnce(new Error("offline"));
  await done();
  await screen.findByTestId("upload-error");
  await settled();
  expect(sharedFolder.files).toEqual(new Set([COPY, OTHER]));
  await done();
  await waitFor(() => expect(onDone).toHaveBeenCalled());
  await settled();
  expect(sharedFolder.files).toEqual(new Set([OTHER]));
});

it("a shared file goes when the person closes the sheet", async () => {
  await open();
  await act(async () => setUpload(null));
  await settled();
  expect(sharedFolder.files).toEqual(new Set([OTHER]));
});

it("a shared file stays while its upload goes on after the sheet was closed", async () => {
  const onDone = await open();
  let read: () => void = () => undefined;
  jest.mocked(readFiles).mockImplementationOnce(() => new Promise((r) => (read = () => r([]))));
  await done();
  await act(async () => setUpload(null));
  await settled();
  expect(sharedFolder.files).toEqual(new Set([COPY, OTHER]));
  await act(async () => read());
  await waitFor(() => expect(onDone).toHaveBeenCalled());
  await settled();
  expect(sharedFolder.files).toEqual(new Set([OTHER]));
});

it("the same share handed over twice keeps its file; another share takes its place", async () => {
  await open();
  await act(async () => setUpload(share(COPY)));
  await settled();
  expect(sharedFolder.files).toEqual(new Set([COPY, OTHER]));
  await act(async () => setUpload(share(OTHER)));
  await settled();
  expect(sharedFolder.files).toEqual(new Set([OTHER]));
});

it("as the app starts it notes what an earlier run left behind", async () => {
  await open();
  await settled();
  expect(Object.keys(JSON.parse(noteMocks.flags.get("cadenza.shared-seen") ?? "{}") as object)).toHaveLength(2);
});

/** A's upload waits as it reads its file, and B takes its place; then A goes on. */
async function overtake(first: string, second: string, anew = false) {
  const onDone = await open(first);
  let read: (ok: boolean) => void = () => undefined;
  jest
    .mocked(readFiles)
    .mockImplementationOnce(() => new Promise((yes, no) => (read = (ok) => (ok ? yes([]) : no(new Error("A is gone"))))));
  await done();
  await act(async () => setUpload(share(second, "b.pdf")));
  if (anew) await act(async () => remake());
  await settled();
  // B is a new upload: it can be sent, whatever A still does.
  expect(screen.queryByTestId("upload-progress")).toBeNull();
  expect(screen.getByLabelText("Remove b.pdf")).toBeTruthy();
  expect(sharedFolder.files).toEqual(new Set([first, second]));
  return { onDone, read: (ok: boolean) => act(async () => read(ok)) };
}

/** B is as it was, and goes with an id of its own. */
async function sendB(second: string, onDone: jest.Mock) {
  await settled();
  expect(sharedFolder.files).toEqual(new Set([second]));
  expect(screen.getByText("b.pdf")).toBeTruthy();
  expect(screen.queryByText("a.pdf")).toBeNull();
  expect(screen.queryByTestId("upload-uploaded", { includeHiddenElements: true })).toBeNull();
  expect(screen.queryByTestId("upload-error")).toBeNull();
  expect(onDone).not.toHaveBeenCalled();
  const before = jest.mocked(publishUpload).mock.calls.map((c) => c[4]);
  await done();
  await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
  expect(jest.mocked(readFiles).mock.lastCall?.[0]).toEqual(share(second, "b.pdf").files);
  expect(before).not.toContain(jest.mocked(publishUpload).mock.lastCall?.[4]);
  await settled();
  expect(sharedFolder.files).toEqual(new Set());
}

describe.each([
  ["ios", COPY, OTHER],
  ["android", `${CACHE}/shared-in/0f8fad5b-d9cb-469f-a165-708677289501/0`, `${CACHE}/shared-in/0f8fad5b-d9cb-469f-a165-708677289502/0`],
] as const)("%s: a share that comes while an older one still uploads", (os, first, second) => {
  beforeEach(() => {
    mockFiles = sharedFilesOn(os);
    sharedFolder.reset(first, second);
  });

  it.each([
    ["ends well", true, false],
    ["ends well after the screen was made anew", true, true],
    ["fails", false, false],
    ["fails after the screen was made anew", false, true],
  ])("can still be sent when that one %s", async (_what, ok, anew) => {
    const { onDone, read } = await overtake(first, second, anew);
    await read(ok);
    expect(publishUpload).toHaveBeenCalledTimes(ok ? 1 : 0);
    await sendB(second, onDone);
  });

  it("can still be sent when that one brings its file up again, which it still has", async () => {
    const { onDone, read } = await overtake(first, second);
    jest.mocked(publishUpload).mockRejectedValueOnce(new ApiError("invalid", 'file "a.pdf" (ca978112ca1b) is not uploaded', 400));
    let again: () => void = () => undefined;
    jest.mocked(readFiles).mockImplementationOnce(() => new Promise((r) => (again = () => r([]))));
    await read(true);
    await waitFor(() => expect(readFiles).toHaveBeenCalledTimes(2));
    expect(jest.mocked(readFiles).mock.lastCall?.[0]).toEqual(share(first).files);
    await settled();
    expect(sharedFolder.files).toEqual(new Set([first, second]));
    expect(screen.getByLabelText("Remove b.pdf")).toBeTruthy();
    await act(async () => again());
    const ids = jest.mocked(publishUpload).mock.calls.map((c) => c[4]);
    expect(ids).toHaveLength(2);
    expect(ids[1]).toBe(ids[0]);
    await sendB(second, onDone);
  });

  it("stays busy with its own upload when that one ends", async () => {
    const { onDone, read } = await overtake(first, second);
    let publish: () => void = () => undefined;
    jest
      .mocked(publishUpload)
      .mockImplementationOnce(() => new Promise((r) => (publish = () => r({ artifact_id: "b", rule: "owner", hidden: true }))));
    await done();
    await read(false);
    await settled();
    // The files can't be taken off while they upload.
    expect(screen.queryByLabelText("Remove b.pdf")).toBeNull();
    expect(screen.getByTestId("upload-uploaded", { includeHiddenElements: true })).toBeTruthy();
    await act(async () => publish());
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
  });
});

it("the same share handed over once more while it uploads is that upload", async () => {
  const onDone = await open();
  let read: () => void = () => undefined;
  jest.mocked(readFiles).mockImplementationOnce(() => new Promise((r) => (read = () => r([]))));
  await done();
  await act(async () => setUpload(share(COPY)));
  expect(screen.queryByLabelText("Remove a.pdf")).toBeNull();
  await act(async () => read());
  await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
  expect(screen.queryByTestId("upload-done")).toBeNull();
});

it("two shares the phone couldn't read are two uploads", async () => {
  await open();
  const unread = (name: string): PendingUpload => ({ files: [{ uri: "file://", name, type: "", problem: "Couldn't be read." }] });
  await act(async () => setUpload(unread("x.pdf")));
  await act(async () => setUpload(unread("y.pdf")));
  expect(screen.getByText("y.pdf")).toBeTruthy();
});
