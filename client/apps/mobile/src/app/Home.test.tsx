import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import type { ComponentProps } from "react";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import * as WebBrowser from "expo-web-browser";
import { countWaiting, RecentStore } from "@cadenza/app-state";
import { PlainError, type Client } from "@cadenza/app-transport";
import { pickFiles } from "../native/files";
import { modalTurns } from "../lib/modalTurns";
import { unsent } from "../lib/unsent";
import { ASK_AGAIN, placeOfSource } from "../lib/newPlace";
import { placeAnswered, savedPlace } from "../native/newPlace";
import { notePrefs } from "../native/notePrefs";
import { pickMedia } from "../native/photos";
import { fakeClient } from "../test/source";
import { aSource, shellOf } from "../test/shellSources";
import type { AccessSheet } from "../features/artifact/AccessSheet";
import type { ArtifactScreen } from "../features/artifact/ArtifactScreen";
import type { CreateSheet } from "../features/library/CreateSheet";
import type { LibraryMenuSheet } from "../features/library/LibraryMenuSheet";
import type { LibraryScreen } from "../features/library/LibraryScreen";
import type { OpenLinkSheet } from "../features/links/OpenLinkSheet";
import type { OpenFileSheet } from "../features/fileshare/OpenFileSheet";
import type { PendingUpload, UploadSheet } from "../features/upload/UploadSheet";
import { Home } from "./Home";
import { screenReaderProblems } from "../test/a11y";

// The screens and sheets are stand-ins that record their latest props, so
// these tests check only Home's wiring.
interface Stubbed {
  Library: ComponentProps<typeof LibraryScreen>;
  "Library:sidebar": ComponentProps<typeof LibraryScreen>;
  Artifact: ComponentProps<typeof ArtifactScreen>;
  Access: ComponentProps<typeof AccessSheet>;
  Create: ComponentProps<typeof CreateSheet>;
  Menu: ComponentProps<typeof LibraryMenuSheet>;
  Link: ComponentProps<typeof OpenLinkSheet>;
  Upload: ComponentProps<typeof UploadSheet>;
  OpenFile: ComponentProps<typeof OpenFileSheet>;
}
type StubProps = Record<string, unknown>;
const mockProps: Record<string, StubProps> = {};
/** The latest props a stand-in was rendered with. */
function last<K extends keyof Stubbed>(name: K): Stubbed[K] {
  const p = mockProps[name];
  if (!p) throw new Error(`${name} was not rendered`);
  return p as unknown as Stubbed[K];
}
const mockLayout = { canShow: false, width: 0, gap: 0 };
let mockCopied = "";
jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true), getStringAsync: jest.fn(async () => mockCopied) }));
jest.mock("expo-web-browser", () => ({ openBrowserAsync: jest.fn(async () => ({})) }));
jest.mock("../native/files", () => ({ pickFiles: jest.fn() }));
jest.mock("../native/photos", () => ({ pickMedia: jest.fn() }));
jest.mock("../native/newPlace", () => ({ savedPlace: jest.fn(async () => ""), placeAnswered: jest.fn(async () => undefined) }));
jest.mock("../native/notePrefs", () => ({
  notePrefs: { flag: jest.fn(async () => false), setFlag: jest.fn(), start: jest.fn(async () => "owner") },
}));
jest.mock("../lib/fold", () => ({ sidebarFor: () => mockLayout }));
function mockStub(name: string, shown: (p: StubProps) => boolean = () => true) {
  const { Text, TextInput } = jest.requireActual<typeof import("react-native")>("react-native");
  const { useContext, useState } = jest.requireActual<typeof import("react")>("react");
  const { AppContext } = jest.requireActual<typeof import("../context")>("../context");
  return function Stub(p: StubProps) {
    const source = useContext(AppContext)?.sourceId;
    const [draft, setDraft] = useState("");
    mockProps[p.sidebar ? `${name}:sidebar` : name] = p;
    if (!shown(p)) return null;
    return (
      <>
        <Text>{[name, source, p.id, p.sourceName].filter(Boolean).join(" ")}</Text>
        {name === "Artifact" ? <TextInput testID="artifact-input" value={draft} onChangeText={setDraft} /> : null}
      </>
    );
  };
}
jest.mock("../features/artifact/PostWebView", () => ({ PostWebView: mockStub("Page") }));
jest.mock("../features/library/LibraryScreen", () => ({ LibraryScreen: mockStub("Library") }));
jest.mock("../features/artifact/ArtifactScreen", () => ({ ArtifactScreen: mockStub("Artifact") }));
jest.mock("../features/artifact/ShareSheet", () => ({ ShareSheet: mockStub("Share") }));
jest.mock("../features/artifact/AccessSheet", () => ({ AccessSheet: mockStub("Access") }));
jest.mock("../features/library/CreateSheet", () => ({ CreateSheet: mockStub("Create", (p) => !!p.visible) }));
jest.mock("../features/library/LibraryMenuSheet", () => ({ LibraryMenuSheet: mockStub("Menu", (p) => !!p.visible) }));
jest.mock("../features/links/OpenLinkSheet", () => ({ OpenLinkSheet: mockStub("Link", (p) => !!p.visible) }));
jest.mock("../features/fileshare/OpenFileSheet", () => ({ OpenFileSheet: mockStub("OpenFile", (p) => !!p.visible) }));
jest.mock("../features/upload/UploadSheet", () => ({ UploadSheet: mockStub("Upload", (p) => !!p.pending) }));

const HOME = aSource("http://cz.local", "Home");
const UPLOAD: PendingUpload = { files: [] };
const WORK = aSource("https://cadenza.work.example", "Work");

async function renderHome(
  o: {
    open?: { source: string; id: string } | null;
    sources?: (typeof HOME)[];
    needsYou?: number;
    upload?: PendingUpload;
    free?: boolean;
  } = {},
) {
  const list = o.sources ?? [HOME];
  const s = shellOf(list, { signedIn: list.map((x) => x.id), libs: [{ counts: { needs_you: o.needsYou ?? 0 } } as never] });
  const setUpload = jest.fn();
  const endUpload = jest.fn((_upload: PendingUpload) => o.free ?? true);
  await render(<Home open={o.open ?? null} upload={o.upload ?? null} setUpload={setUpload} endUpload={endUpload} />, {
    wrapper: s.Wrapper,
  });
  return { ...s, setUpload, endUpload };
}

beforeEach(() => {
  for (const k of Object.keys(mockProps)) delete mockProps[k];
  Object.assign(mockLayout, { canShow: false, width: 0, gap: 0 });
});

describe("Home", () => {
  it("shows the library with the app bar; + opens Create and ⋯ the menu", async () => {
    await renderHome();
    expect(screen.getByText("Library")).toBeTruthy();
    expect(screen.queryByText("Create")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Add" }));
    expect(screen.getByText("Create")).toBeTruthy();
    await act(() => last("Create").onClose());
    await fireEvent.press(screen.getByRole("button", { name: "More" }));
    expect(screen.getByText("Menu")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("opens artifacts, settings, a server and sign-in from the library and menu", async () => {
    const { shell } = await renderHome();
    await act(() => last("Library").onOpen("cz.local", "t1"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "cz.local", id: "t1" });
    await act(() => last("Library").onSignIn("cz.local"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source", url: HOME.url, trusted: true } });
    await act(() => last("Menu").onSettings());
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "settings" } });
    await act(() => last("Menu").onSource(HOME.id));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "source-settings", source: HOME.id } });
    await act(() => last("Menu").onAddSource());
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source" } });
    await act(() => last("Menu").onNotifications?.());
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "notifications" } });
  });

  describe("where a new canvas goes", () => {
    const newCanvas = () => act(async () => last("Create").onCanvas?.());
    const canvasOn = (source: string) => ({ type: "push", screen: { name: "canvas", source } });
    beforeEach(() => {
      jest.mocked(placeAnswered).mockClear();
    });

    it("is asked once for a note, with nothing picked, and the answer is kept without a tick", async () => {
      const { shell } = await renderHome({ sources: [HOME, WORK] });
      await newCanvas();
      expect(shell.nav).not.toHaveBeenCalled();
      expect(screen.getByRole("header", { name: "Where should it go?" })).toBeTruthy();
      expect(screen.getByTestId("place-go")).toBeDisabled();
      expect(screen.queryByRole("checkbox", { name: "Don't ask again" })).toBeNull();
      expect(screen.getByText("New notes go there from now on. You can change this in Settings.")).toBeTruthy();
      await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
      await fireEvent.press(screen.getByTestId("place-go"));
      expect(shell.nav).toHaveBeenLastCalledWith(canvasOn(WORK.id));
      expect(placeAnswered).toHaveBeenLastCalledWith(WORK.id, true);
    });

    it("is the default without a question", async () => {
      const { shell } = await renderHome({ sources: [HOME, WORK] });
      jest.mocked(savedPlace).mockResolvedValueOnce(placeOfSource(WORK.id));
      await newCanvas();
      expect(shell.nav).toHaveBeenLastCalledWith(canvasOn(WORK.id));
      expect(screen.queryByTestId("place-sheet")).toBeNull();
    });

    it("is one tap from the library for a note once a place was chosen for good", async () => {
      const { shell } = await renderHome();
      jest.mocked(savedPlace).mockResolvedValueOnce(placeOfSource(HOME.id));
      await fireEvent.press(screen.getByRole("button", { name: "New note" }));
      expect(shell.nav).toHaveBeenLastCalledWith(canvasOn(HOME.id));
    });

    it("is this phone only once the person chose it when asked, and from then on without a question", async () => {
      const { shell } = await renderHome({ sources: [HOME, WORK] });
      await fireEvent.press(screen.getByRole("button", { name: "New note" }));
      await fireEvent.press(screen.getByTestId("place-phone"));
      expect(shell.nav).toHaveBeenLastCalledWith(canvasOn("phone"));
      expect(screen.queryByTestId("place-sheet")).toBeNull();
      expect(notePrefs.setFlag).toHaveBeenCalledWith("notesOnPhone", true);
      jest.mocked(shell.nav).mockClear();
      jest.mocked(notePrefs.flag).mockResolvedValueOnce(true);
      await fireEvent.press(screen.getByRole("button", { name: "New note" }));
      expect(shell.nav).toHaveBeenLastCalledWith(canvasOn("phone"));
    });

    it("is this phone only while no source is signed in", async () => {
      const s = shellOf([HOME], { signedIn: [] });
      await render(<Home open={null} upload={null} setUpload={jest.fn()} endUpload={() => true} />, { wrapper: s.Wrapper });
      await fireEvent.press(screen.getByRole("button", { name: "New note" }));
      expect(s.shell.nav).toHaveBeenLastCalledWith(canvasOn("phone"));
    });

    it("has the only source chosen already, so Continue works at once", async () => {
      const { shell } = await renderHome();
      await newCanvas();
      expect(screen.getByRole("radio", { name: "Home" })).toBeChecked();
      expect(screen.getByTestId("place-go")).not.toBeDisabled();
      await fireEvent.press(screen.getByTestId("place-go"));
      expect(shell.nav).toHaveBeenLastCalledWith(canvasOn(HOME.id));
      expect(placeAnswered).toHaveBeenLastCalledWith(HOME.id, true);
    });

    it("is asked after the default was removed, also with one source left", async () => {
      const { shell } = await renderHome();
      jest.mocked(savedPlace).mockResolvedValueOnce(ASK_AGAIN);
      await newCanvas();
      expect(shell.nav).not.toHaveBeenCalled();
      expect(screen.getByRole("radio", { name: "Home" })).toBeChecked();
      await fireEvent.press(screen.getByTestId("place-go"));
      expect(shell.nav).toHaveBeenLastCalledWith(canvasOn(HOME.id));
    });

    it("is asked with one source too, for a note can stay on this phone only", async () => {
      const { shell } = await renderHome();
      await newCanvas();
      expect(shell.nav).not.toHaveBeenCalled();
      await fireEvent.press(screen.getByTestId("place-phone"));
      expect(shell.nav).toHaveBeenLastCalledWith(canvasOn("phone"));
      expect(notePrefs.setFlag).toHaveBeenCalledWith("notesOnPhone", true);
      expect(placeAnswered).not.toHaveBeenCalled();
    });

    it("isn't asked for a .cadenza file with one source", async () => {
      await renderHome();
      await act(async () => last("Create").onOpenFile?.());
      expect(screen.queryByTestId("place-sheet")).toBeNull();
      expect(last("OpenFile")).toMatchObject({ visible: true, from: HOME.id });
    });

    it("is asked for a .cadenza file too, which then opens on that source", async () => {
      jest.useFakeTimers();
      try {
        await renderHome({ sources: [HOME, WORK] });
        await act(async () => last("Create").onOpenFile?.());
        await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
        await fireEvent.press(screen.getByTestId("place-go"));
        await act(async () => jest.runOnlyPendingTimers());
        expect(last("OpenFile")).toMatchObject({ visible: true, from: WORK.id });
        expect(placeAnswered).toHaveBeenCalledTimes(1);
      } finally {
        jest.useRealTimers();
      }
    });
  });

  it("says which source needs a newer app above the library, until it is dismissed", async () => {
    const dismissUpdate = jest.fn();
    const s = shellOf([HOME, WORK], { updateFor: WORK, over: { dismissUpdate } });
    const { rerender } = await render(<Home open={null} upload={null} setUpload={jest.fn()} endUpload={() => true} />, {
      wrapper: s.Wrapper,
    });
    expect(screen.getByText("Update Cadenza")).toBeTruthy();
    expect(screen.getByText("Work needs a newer version of this app. Update it where you installed it.")).toBeTruthy();
    expect(screen.getByText("Library")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Dismiss the update notice" }));
    expect(dismissUpdate).toHaveBeenCalledTimes(1);
    Object.assign(s.shell, { dismissUpdate: undefined });
    await rerender(<Home open={null} upload={null} setUpload={jest.fn()} endUpload={() => true} />);
    expect(screen.queryByText("Update Cadenza")).toBeNull();
  });

  it("uploads picked files and photos, and says why picking failed", async () => {
    const { shell, setUpload } = await renderHome();
    const file = { uri: "file:///a.pdf", name: "a.pdf" };
    jest.mocked(pickFiles).mockResolvedValueOnce([file] as never);
    await act(() => last("Create").onFiles());
    expect(setUpload).toHaveBeenCalledWith({ files: [file] });
    jest.mocked(pickMedia).mockResolvedValueOnce({ files: [], photos: [file] } as never);
    await act(() => last("Create").onCamera());
    expect(pickMedia).toHaveBeenLastCalledWith("camera");
    expect(setUpload).toHaveBeenCalledWith({ files: [], photos: [file] });
    jest.mocked(pickMedia).mockResolvedValueOnce({ files: [file], photos: [] } as never);
    await act(() => last("Create").onLibrary());
    expect(pickMedia).toHaveBeenLastCalledWith("library");
    expect(setUpload).toHaveBeenCalledWith({ files: [file], photos: [] });
    jest.mocked(pickFiles).mockResolvedValueOnce([]);
    await act(() => last("Create").onFiles());
    expect(setUpload).toHaveBeenCalledTimes(3);
    jest.mocked(pickMedia).mockRejectedValueOnce(new PlainError("Camera is off for Cadenza"));
    await act(() => last("Create").onCamera());
    expect(shell.toast).toHaveBeenCalledWith("Camera is off for Cadenza.");
    const log = jest.spyOn(console, "warn").mockImplementation(() => undefined);
    const raw = new Error("Calling the 'launchCameraAsync' function has failed\n→ Caused by: Missing camera permission");
    jest.mocked(pickMedia).mockRejectedValueOnce(raw);
    await act(() => last("Create").onCamera());
    expect(shell.toast).toHaveBeenLastCalledWith("Couldn't add photos or videos. Try again.");
    expect(log).toHaveBeenCalledWith(expect.any(String), raw);
    log.mockRestore();
  });

  it("opens what you uploaded, which shows in the library at once", async () => {
    const { shell } = await renderHome();
    await act(() => last("Upload").onDone(HOME.id, "u1"));
    expect(shell.sources.library.returned).toHaveBeenCalledWith(HOME.id, "u1");
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: HOME.id, id: "u1" });
  });

  it("stays where it is after an upload when other files wait in the sheet by then", async () => {
    const { shell, setUpload, endUpload } = await renderHome({ upload: UPLOAD, free: false });
    await act(() => last("Upload").onDone(HOME.id, "u1"));
    expect(endUpload).toHaveBeenCalledWith(UPLOAD);
    expect(shell.sources.library.returned).toHaveBeenCalledWith(HOME.id, "u1");
    expect(shell.nav).not.toHaveBeenCalled();
    expect(setUpload).not.toHaveBeenCalled();
  });

  it("opens a pasted link to a signed-in source, and Open a link closes", async () => {
    const { shell } = await renderHome();
    await act(() => last("Create").onLink());
    expect(screen.getByText("Link")).toBeTruthy();
    await act(() => last("Link").onOpen("http://cz.local/a/t_42"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "cz.local", id: "t_42" });
    expect(screen.queryByText("Link")).toBeNull();
  });

  it("opens a public link in the browser and keeps it in Recently viewed, named by its source", async () => {
    const recent = new RecentStore({ shelf: { read: async () => null, write: async () => undefined } });
    await recent.load();
    const call = jest.fn(async (_name: string, _opts?: unknown) => ({ title: "Release notes" }));
    const s = shellOf([HOME], { signedIn: [HOME.id], client: { call } as unknown as Client, over: { recent } });
    const turn = jest.spyOn(modalTurns, "system");
    await render(<Home open={null} upload={null} setUpload={jest.fn()} endUpload={() => true} />, { wrapper: s.Wrapper });
    await act(() => last("Library").onOpenLink("http://cz.local/p/release"));
    expect(WebBrowser.openBrowserAsync).toHaveBeenCalledWith("http://cz.local/p/release");
    // On iOS the browser takes its turn after a sheet.
    expect(turn).toHaveBeenCalledTimes(1);
    turn.mockRestore();
    expect(call).toHaveBeenCalledWith("link-resolve", { query: { url: "http://cz.local/p/release" } });
    expect(recent.getState().entries).toEqual([
      expect.objectContaining({ url: "http://cz.local/p/release", kind: "public", title: "Release notes", where: "cz.local" }),
    ]);
  });

  it("opens a copy sent to you in the app, also when its link has another address than the source", async () => {
    jest.mocked(WebBrowser.openBrowserAsync).mockClear();
    const link = "https://cadenza.example/s/trip1234";
    const libs = [{ source: HOME, items: [{ id: "c1", author: "shared", shared_url: link }] }] as never;
    const s = shellOf([HOME], { signedIn: [HOME.id], libs });
    await render(<Home open={null} upload={null} setUpload={jest.fn()} endUpload={() => true} />, { wrapper: s.Wrapper });
    const screenOf = { type: "push", screen: { name: "shared-copy", source: HOME.id, slug: "trip1234" } };
    await act(() => last("Library").onOpenLink(link));
    expect(s.shell.nav).toHaveBeenLastCalledWith(screenOf);
    await act(() => last("Library").onOpenLink("http://cz.local/s/trip1234"));
    expect(s.shell.nav).toHaveBeenLastCalledWith(screenOf);
    expect(s.shell.nav).toHaveBeenCalledTimes(2);
    expect(WebBrowser.openBrowserAsync).not.toHaveBeenCalled();
  });

  it("copies an artifact's private web link instead of sending it to the share sheet, and opens its access sheet", async () => {
    const copy = jest.mocked(Clipboard.setStringAsync);
    copy.mockClear();
    const { shell } = await renderHome({ sources: [HOME, WORK] });
    await act(() => last("Library").menu.copyLink(WORK.id, "t7"));
    expect(copy).toHaveBeenCalledWith("https://cadenza.work.example/a/t7");
    expect(shell.toast).toHaveBeenCalledWith("Copied");
    await act(() => last("Library").menu.access(WORK.id, "t7"));
    expect(screen.getByText("Access cadenza.work.example t7")).toBeTruthy();
    await act(() => last("Access").onClose());
    expect(screen.queryByText(/^Access/)).toBeNull();
  });

  it("closes the agent sheet when another source opens", async () => {
    const { setUpload } = await renderHome({ sources: [HOME, WORK] });
    await act(() => last("Library").menu.access(HOME.id, "t1"));
    expect(screen.getByText("Access cz.local t1")).toBeTruthy();
    await screen.rerender(<Home open={{ source: WORK.id, id: "t1" }} upload={null} setUpload={setUpload} endUpload={() => true} />);
    expect(screen.queryByText(/^Access/)).toBeNull();
  });

  it("closes the library's Share sheet when a notification opens a different artifact", async () => {
    const { setUpload } = await renderHome();
    await act(() => last("Library").menu.share?.(HOME.id, "t1", "First", "canvas"));
    expect(screen.getByText("Share cz.local t1")).toBeTruthy();
    await screen.rerender(<Home open={{ source: HOME.id, id: "t2" }} upload={null} setUpload={setUpload} endUpload={() => true} />);
    expect(screen.getByText("Artifact cz.local t2")).toBeTruthy();
    expect(screen.queryByText("Share cz.local t1")).toBeNull();
  });

  it("opens a finished upload", async () => {
    const { shell } = await renderHome();
    await act(() => last("Upload").onDone("cz.local", "t9"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "cz.local", id: "t9" });
  });

  it("shows an open artifact in its source, naming the source only when there are several", async () => {
    const { shell } = await renderHome({ open: { source: "cz.local", id: "t1" } });
    expect(screen.getByText("Artifact cz.local t1")).toBeTruthy();
    expect(screen.queryByText("Library")).toBeNull();
    expect(last("Artifact").bar.sidebar).toBeUndefined();
    await act(() => last("Artifact").bar.onBack());
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
    await renderHome({ open: { source: WORK.id, id: "t2" }, sources: [HOME, WORK] });
    expect(screen.getByText("Artifact cadenza.work.example t2 Work")).toBeTruthy();
  });

  it("keeps the artifact's unsent input when the sidebar is toggled", async () => {
    Object.assign(mockLayout, { canShow: true, width: 320, gap: 0 });
    await renderHome({ open: { source: "cz.local", id: "t1" } });
    await fireEvent.changeText(screen.getByTestId("artifact-input"), "half-written answer");
    expect(screen.getByTestId("artifact-input").props.value).toBe("half-written answer");
    await act(() => last("Artifact").bar.sidebar?.toggle());
    expect(screen.getByText("Library")).toBeTruthy();
    expect(screen.getByTestId("artifact-input").props.value).toBe("half-written answer");
    await act(() => last("Artifact").bar.sidebar?.toggle());
    expect(screen.getByTestId("artifact-input").props.value).toBe("half-written answer");
  });

  it("lets a web page in full screen cover the sidebar, keeping the artifact and the library mounted", async () => {
    Object.assign(mockLayout, { canShow: true, width: 320, gap: 0 });
    await renderHome({ open: { source: "cz.local", id: "t1" } });
    await act(() => last("Artifact").bar.sidebar?.toggle());
    await fireEvent.changeText(screen.getByTestId("artifact-input"), "half");
    const cover = { position: "absolute", top: 0, right: 0, bottom: 0, left: 0 } as const;
    await act(() => last("Artifact").onFullScreen?.(true));
    expect(screen.getByTestId("artifact-pane")).toHaveStyle(cover);
    expect(screen.queryByTestId("sidebar")).toBeNull();
    expect(screen.getByTestId("sidebar", { includeHiddenElements: true })).toBeTruthy();
    await act(() => last("Artifact").onFullScreen?.(false));
    expect(screen.getByTestId("artifact-pane")).not.toHaveStyle(cover);
    expect(screen.getByTestId("sidebar")).toBeTruthy();
    expect(screen.getByTestId("artifact-input").props.value).toBe("half");
  });
  it("on a Fold shows the library beside the artifact when the sidebar is toggled", async () => {
    Object.assign(mockLayout, { canShow: true, width: 320, gap: 0 });
    await renderHome({ open: { source: "cz.local", id: "t1" }, needsYou: 3 });
    expect(last("Artifact").bar.sidebar).toMatchObject({ shown: false, needsYou: 3 });
    expect(screen.queryByText("Library")).toBeNull();
    await act(() => last("Artifact").bar.sidebar?.toggle());
    expect(screen.getByText("Library")).toBeTruthy();
    expect(last("Library:sidebar").selected).toEqual({ source: "cz.local", id: "t1" });
    expect(screen.getByText("Artifact cz.local t1")).toBeTruthy();
  });
});

describe("New from a template", () => {
  beforeEach(() => unsent.forget(HOME.id));
  const entry = { name: "weekly", kind: "block", source: "agent", group: "yours", use_for: "Every Monday" };
  const fields = [
    { name: "week", type: "text", label: "Week" },
    { name: "sales", label: "Sales", type: "list", max: 1, fields: [{ name: "total", type: "number", label: "Total" }] },
  ];
  async function add(
    features: string[],
    recent: unknown[] = [],
    definition: unknown = { fields, sample: { week: "Never copy this" } },
    listed: unknown = entry,
  ) {
    const { client, call } = fakeClient({
      version: { features },
      catalog: { recent, items: [listed] },
      "catalog-item": { entry, definition },
      "page-preview": { view: { slots: [] }, html: { abc: "<b>Monday</b>" } },
      "page-new": { artifact_id: "t_new" },
    });
    const { Wrapper, shell } = shellOf([HOME], { signedIn: [HOME.id], client });
    await render(<Home open={null} upload={null} setUpload={jest.fn()} endUpload={() => true} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Add" }));
    return { call, shell };
  }
  it("leaves templates out on an older source", async () => {
    await add([]);
    expect(last("Create").onTemplate).toBeUndefined();
  });
  it("offers recent picks but never fills from the sample", async () => {
    await add(["templates"], [entry]);
    expect(last("Create").onTemplate).toBeDefined();
    await act(() => last("Create").onTemplate?.());
    await fireEvent.press(screen.getByText("Weekly"));
    expect(screen.getByText("New from Weekly")).toBeTruthy();
    expect(screen.getByLabelText("Week").props.value).toBe("");
  });
  it("says of a deleted block that it was added again, and doesn't open it", async () => {
    await add(["templates"], [{ ...entry, missing: entry.name }]);
    await act(() => last("Create").onTemplate?.());
    await fireEvent.press(screen.getByText("Weekly"));
    expect(screen.getByText("Deleted, and added again")).toBeTruthy();
    expect(screen.queryByText("New from Weekly")).toBeNull();
  });
  it("finds a block in Browse however its accents are typed", async () => {
    await add(["templates"], [], undefined, { ...entry, use_for: "Báo cáo tuần, hòa nhập" });
    await act(() => last("Create").onTemplate?.());
    await fireEvent.press(screen.getByText("Browse all"));
    const search = screen.getByLabelText("Search templates and blocks");
    for (const q of ["hoà", "hòa", "báo cáo".normalize("NFD"), "bao cao"]) {
      await fireEvent.changeText(search, q);
      expect([q, screen.queryAllByText("Weekly").length]).toEqual([q, 1]);
    }
    await fireEvent.changeText(search, "hoá");
    expect(screen.getByText("No matches")).toBeTruthy();
  });
  it("uses a title field once and fills a built-in list of links without JSON", async () => {
    const item = { ...entry, kind: "template", name: "brief" };
    const { call } = await add(["templates"], [item], {
      slots: [
        { name: "title", label: "Title", block: "text", required: true },
        { name: "sources", label: "Sources", block: "links" },
      ],
    });
    await act(() => last("Create").onTemplate?.());
    await fireEvent.press(screen.getByText("Brief"));
    expect(screen.getAllByLabelText("Title")).toHaveLength(1);
    await fireEvent.changeText(screen.getByLabelText("Title"), "News");
    await fireEvent.press(screen.getByText("Add Sources"));
    await fireEvent.changeText(screen.getByLabelText("Link title"), "Read");
    await fireEvent.changeText(screen.getByLabelText("URL"), "https://example.org");
    await fireEvent.press(screen.getByText("Create"));
    expect(call).toHaveBeenCalledWith("page-new", {
      body: expect.objectContaining({
        title: "News",
        rule: "owner",
        hidden: true,
        data: { title: "News", sources: [{ title: "Read", url: "https://example.org" }] },
      }),
    });
  });
  it.each(["owner", "level"] as const)("a page only you can see is just that with New notes on %s", async (start) => {
    jest.mocked(notePrefs.start).mockResolvedValue(start);
    const { call } = await add(["templates"], [entry]);
    await act(() => last("Create").onTemplate?.());
    await fireEvent.press(screen.getByText("Weekly"));
    expect(screen.getByText(/Only you can see it in/)).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Title"), "My week");
    await fireEvent.changeText(screen.getByLabelText("Week"), "Monday");
    await fireEvent.press(screen.getByText("Create"));
    expect(call).toHaveBeenCalledWith("page-new", { body: expect.objectContaining({ rule: "owner", hidden: true }) });
    jest.mocked(notePrefs.start).mockResolvedValue("owner");
  });
  it("asks for a required choice before sending a preview or creating", async () => {
    const { call } = await add(["templates"], [entry], {
      fields: [{ name: "status", label: "Status", type: "choice", choices: ["Open", "Closed"], required: true }],
    });
    await act(() => last("Create").onTemplate?.());
    jest.useFakeTimers();
    try {
      await fireEvent.press(screen.getByText("Weekly"));
      await fireEvent.changeText(screen.getByLabelText("Title"), "This week");
      await act(async () => {
        await jest.advanceTimersByTimeAsync(301);
      });
      expect(call.mock.calls.filter(([name]) => name === "page-preview")).toHaveLength(0);
      expect(screen.getByRole("button", { name: "Create" }).props.accessibilityState.disabled).toBe(true);
      await fireEvent.press(screen.getByText("Open"));
      await act(async () => {
        await jest.advanceTimersByTimeAsync(299);
      });
      expect(call.mock.calls.filter(([name]) => name === "page-preview")).toHaveLength(0);
      await act(async () => {
        await jest.advanceTimersByTimeAsync(1);
      });
      expect(call).toHaveBeenCalledWith("page-preview", { body: { template: "weekly", data: { status: "Open" } } });
      expect(screen.getByRole("button", { name: "Create" }).props.accessibilityState.disabled).toBe(false);
    } finally {
      jest.useRealTimers();
    }
  });
  it("keeps a filled-in form when the sheet is left, until the page is made or it is emptied", async () => {
    const { call } = await add(["templates"], [entry]);
    await act(() => last("Create").onTemplate?.());
    await fireEvent.press(screen.getByText("Weekly"));
    await fireEvent.changeText(screen.getByLabelText("Week"), "Monday");
    await fireEvent.press(screen.getByTestId("sheet-back"));
    await fireEvent.press(screen.getByText("Weekly"));
    expect(screen.getByLabelText("Week").props.value).toBe("Monday");
    expect(countWaiting(unsent.all(HOME.id), 0)).toEqual({ answers: 0, comments: 0, canvases: 0, forms: 1 });
    await fireEvent.press(screen.getByText("Start empty"));
    expect(screen.getByLabelText("Week").props.value).toBe("");
    await fireEvent.changeText(screen.getByLabelText("Week"), "Friday");
    await fireEvent.changeText(screen.getByLabelText("Title"), "My week");
    await fireEvent.press(screen.getByText("Create"));
    expect(call).toHaveBeenCalledWith("page-new", { body: expect.objectContaining({ data: { week: "Friday" } }) });
    expect(unsent.all(HOME.id)).toEqual([]);
  });
  it("asks for the same page again after a lost answer, until the words change", async () => {
    const { call } = await add(["templates"], [entry]);
    const answer = call.getMockImplementation()!;
    call.mockImplementation((name, ...rest) =>
      name === "page-new" ? Promise.reject(new PlainError("The answer was lost.")) : answer(name, ...rest),
    );
    const ids = () =>
      call.mock.calls.flatMap(([name, input]) => (name === "page-new" ? [(input as { body: { retry_id: string } }).body.retry_id] : []));
    await act(() => last("Create").onTemplate?.());
    await fireEvent.press(screen.getByText("Weekly"));
    await fireEvent.changeText(screen.getByLabelText("Week"), "Friday");
    await fireEvent.changeText(screen.getByLabelText("Title"), "My week");
    await fireEvent.press(screen.getByText("Create"));
    await screen.findByText("The answer was lost.");
    await fireEvent.press(screen.getByTestId("sheet-back"));
    await fireEvent.press(screen.getByText("Weekly"));
    await fireEvent.press(screen.getByText("Create"));
    expect(ids()).toHaveLength(2);
    expect(ids()[1]).toBe(ids()[0]);
    await fireEvent.changeText(screen.getByLabelText("Week"), "Monday");
    await fireEvent.press(screen.getByText("Create"));
    expect(new Set(ids()).size).toBe(2);
  });
  it("takes a table typed or pasted as cells", async () => {
    const item = { ...entry, kind: "template", name: "sums" };
    const { call } = await add(["templates"], [item], { slots: [{ name: "results", label: "Results", block: "table", required: true }] });
    await act(() => last("Create").onTemplate?.());
    await fireEvent.press(screen.getByText("Sums"));
    expect(screen.queryByPlaceholderText("JSON")).toBeNull();
    await fireEvent.changeText(screen.getByLabelText("Title"), "Sums");
    mockCopied = "Name\tSum\nAn\t5\n";
    await fireEvent.press(screen.getByText("Paste cells"));
    expect(screen.getByLabelText("Row 1, Sum").props.value).toBe("5");
    await fireEvent.changeText(screen.getByLabelText("Column 2"), "");
    expect(screen.getAllByText(/Name column 2\./)).toHaveLength(1);
    await fireEvent.changeText(screen.getByLabelText("Column 2"), "Total");
    await fireEvent.press(screen.getByText("Add row"));
    await fireEvent.changeText(screen.getByLabelText("Row 2, Name"), "Bob");
    await fireEvent.press(screen.getByText("Create"));
    const results = {
      columns: ["Name", "Total"],
      rows: [
        ["An", "5"],
        ["Bob", ""],
      ],
    };
    expect(call).toHaveBeenCalledWith("page-new", { body: expect.objectContaining({ data: { results } }) });
  });
  it("browses, fills and previews a block before creating a private page", async () => {
    const { call, shell } = await add(["templates"]);
    expect(last("Create").onTemplate).toBeDefined();
    await act(() => last("Create").onTemplate?.());
    expect(screen.getByText("Nothing used yet")).toBeTruthy();
    await fireEvent.press(screen.getByText("Browse all"));
    expect(screen.getAllByText("Yours")).toHaveLength(2); // the filter and the group
    await fireEvent.press(screen.getByText("Templates"));
    expect(screen.queryByText("Weekly")).toBeNull();
    await fireEvent.press(screen.getByText("Blocks"));
    await fireEvent.press(screen.getByText("Weekly"));
    await fireEvent.changeText(screen.getByLabelText("Title"), "My week");
    await fireEvent.changeText(screen.getByLabelText("Week"), "Monday");
    await fireEvent.press(screen.getByText("Add Sales"));
    expect(screen.queryByText("Add Sales")).toBeNull();
    await fireEvent.changeText(screen.getByLabelText("Total"), "0");
    const data = { week: "Monday", sales: [{ total: 0 }] };
    await fireEvent.press(screen.getByRole("tab", { name: "Page" }));
    await screen.findByText("Page cz.local");
    expect(call).toHaveBeenCalledWith("page-preview", { body: { template: "weekly", data } });
    const resolve = mockProps.Page!.resolveFile as (hash: string) => Promise<string>;
    expect(decodeURIComponent(await resolve("abc"))).toContain("<b>Monday</b>");
    await fireEvent.press(screen.getByRole("tab", { name: "Form" }));
    expect(screen.getByLabelText("Total").props.value).toBe("0");
    await fireEvent.press(screen.getByText("Create"));
    expect(call).toHaveBeenCalledWith("page-new", {
      body: { template: "weekly", data, title: "My week", rule: "owner", hidden: true, retry_id: expect.any(String) },
    });
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: HOME.id, id: "t_new" });
  });
});
