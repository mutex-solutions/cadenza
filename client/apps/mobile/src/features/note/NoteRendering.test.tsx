// The note screen between editor messages, keyboard events and a trip to the background.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { AppState } from "react-native";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { createClient } from "@cadenza/app-transport";
import { fakeKeyboard } from "../../test/keyboard";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { HOME, source } from "../../test/noteSource";
import { shellOf } from "../../test/shellSources";
import { renderTrace } from "../../test/renderTrace";
import { notRead } from "../../ui/spoken";
import { NoteScreen } from "./NoteScreen";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));

beforeEach(() => {
  jest.useFakeTimers({ doNotFake: ["performance"] });
  notePage.reset();
  noteMocks.reset();
});
afterEach(() => {
  jest.useRealTimers();
});

it("keeps the editor connected across edits", async () => {
  const s = source();
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.client });
  await render(<NoteScreen at={{ place: HOME.id }} place={s.place} />, { wrapper: Wrapper });
  const count = notePage.got.length;
  expect(notePage.got.some((m) => m.type === "open")).toBe(true);
  await act(async () => notePage.type("First"));
  await act(async () => notePage.type("First word"));
  expect(notePage.got.slice(count).map((m) => m.type)).toEqual([]);
});

it("tells a screen reader when Bold and Italic are on, and has no stop where nothing is said yet", async () => {
  const s = source();
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.client });
  await render(<NoteScreen at={{ place: HOME.id }} place={s.place} />, { wrapper: Wrapper });
  await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
  const status = screen.getByTestId("note-status");
  expect([status.props.accessibilityLabel, status.props.accessible]).toEqual(["", false]);
  const on = () => ["Bold", "Italic"].map((name) => screen.getByLabelText(name).props.accessibilityState.selected);
  expect(on()).toEqual([false, false]);
  await act(async () => notePage.select({ from: 3, to: 3, task: null, bold: true, italic: false }));
  expect(on()).toEqual([true, false]);
  await act(async () => notePage.select({ from: 9, to: 9, task: null, bold: false, italic: true }));
  expect(on()).toEqual([false, true]);
});

it("reads the note's state as a text, never dimmed, and passes over the dot between place and readers", async () => {
  const s = source();
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.client });
  await render(<NoteScreen at={{ place: HOME.id }} place={s.place} />, { wrapper: Wrapper });
  await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
  expect(screen.getByTestId("note-status")).toBeEnabled();
  await act(async () => notePage.type("First"));
  const status = screen.getByTestId("note-status");
  expect(status.props).toMatchObject({ accessible: true, accessibilityRole: "text", accessibilityLabel: expect.stringMatching(/./) });
  expect(status).toBeEnabled();
  expect(screen.queryByText("·")).toBeNull();
  expect(screen.getByText("·", { includeHiddenElements: true }).props).toMatchObject(notRead);
});

it("shows Tick on a checklist line only", async () => {
  const s = source();
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.client });
  await render(<NoteScreen at={{ place: HOME.id }} place={s.place} />, { wrapper: Wrapper });
  await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
  expect(screen.queryByTestId("note-tick")).toBeNull();
  await act(async () => notePage.select({ from: 3, to: 3, task: "open" }));
  await fireEvent.press(screen.getByLabelText("Tick"));
  expect(notePage.got.at(-1)).toEqual({ type: "do", action: "tick" });
  await act(async () => notePage.select({ from: 3, to: 3, task: "done" }));
  expect(screen.getByLabelText("Untick")).toBeTruthy();
  await act(async () => notePage.select({ from: 0, to: 0, task: null }));
  expect(screen.queryByTestId("note-tick")).toBeNull();
  // Two moves can arrive before the toolbar draws.
  await act(async () => {
    notePage.select({ from: 3, to: 3, task: "open" });
    notePage.select({ from: 0, to: 0, task: null });
  });
  expect(screen.queryByTestId("note-tick")).toBeNull();
});

it("keeps caret motion inside the editor when the checklist state stays the same", async () => {
  const keyboard = fakeKeyboard();
  jest.mocked(AppState.addEventListener).mockClear();
  try {
    const s = source();
    // Measure the save separately from the access label and the menu it updates.
    let release!: () => void;
    const access = new Promise<void>((resolve) => (release = resolve));
    s.place.client = createClient({
      fetch: async (url, init) => {
        const response = await s.server.fetch(url, init);
        if (String(url).endsWith("/artifacts/t_1/access")) await access;
        return response;
      },
    });
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.place.client });
    const trace = renderTrace("NoteScreen", () => s.server.calls.map((c) => c.path.replace(/drafts\/[^/]+\//, "drafts/:id/")));
    let messages = 0;
    const step = (action: string, count: number, sent: string[] = []) => {
      trace.step(action, count, sent);
      const got = notePage.got.slice(messages).map((m) => m.type);
      expect(got).toEqual(action === "note open" ? ["pictures", "look", "open", "do"] : []);
      messages = notePage.got.length;
    };
    const view = await render(trace.wrap(<NoteScreen at={{ place: HOME.id }} place={s.place} />), { wrapper: Wrapper });
    step("note open", 4, ["/api/v1/access"]);
    expect(notePage.got.some((m) => m.type === "open")).toBe(true);
    await keyboard.show(300);
    step("keyboard up", 1);
    await act(async () => notePage.type("Word"));
    step("note key", 1);
    await act(async () => notePage.select({ from: 4, to: 4, task: null }));
    step("caret after typing", 0);
    await act(async () => notePage.select({ from: 2, to: 2, task: null }));
    step("move caret", 0);
    await keyboard.hide();
    step("keyboard down", 1);
    for (const state of ["background", "active"]) {
      await act(async () =>
        jest.mocked(AppState.addEventListener).mock.calls.forEach(([kind, f]) => {
          if (kind === "change") (f as (s: string) => void)(state);
        }),
      );
      if (state === "background") {
        step(state, 2, [
          "/api/v1/version",
          "/api/v1/drafts",
          "/api/v1/version",
          "/api/v1/drafts/:id/publish",
          "/api/v1/artifacts/t_1/access",
          "/api/v1/artifacts/t_1/copies",
          "/api/v1/version",
        ]);
        await act(async () => release());
        step("agent access", 2);
        expect(screen.getByTestId("note-who")).toHaveTextContent("All my agents");
      } else step(state, 0);
    }
    await view.unmount();
  } finally {
    keyboard.restore();
  }
});

it("shows a drawing by its picture without handing the page its source", async () => {
  const s = source();
  s.server.note("t1", "![Map](map.excalidraw)");
  const sha256 = "a".repeat(64);
  const name = `drawing-${sha256}.webp`;
  s.server.notes.get("t1")!.versions[0]!.files = [
    { sha256, name: "map.excalidraw", type: "application/octet-stream", size: 3 },
    { sha256: "b".repeat(64), name, type: "image/webp", size: 3 },
  ];
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.place.client });
  await render(<NoteScreen at={{ place: HOME.id, artifactId: "t1" }} place={s.place} />, { wrapper: Wrapper });
  const urls = expect.objectContaining({ "map.excalidraw": "data:image/png;base64,bbbb" });
  await waitFor(() => expect(notePage.got).toContainEqual({ type: "pictures", urls }));
});

it("gives the page the note's pictures by their names, and no other file", async () => {
  const s = source();
  s.server.note("t1", "![plan](plan.png)");
  const file = (name: string, type: string, c: string) => ({ sha256: c.repeat(64), name, type, size: 3 });
  s.server.notes.get("t1")!.versions[0]!.files = [file("plan.png", "image/png", "a"), file("notes.pdf", "application/pdf", "b")];
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.place.client });
  await render(<NoteScreen at={{ place: HOME.id, artifactId: "t1" }} place={s.place} />, { wrapper: Wrapper });
  await waitFor(() => expect(notePage.got).toContainEqual({ type: "pictures", urls: { "plan.png": "data:image/png;base64,aaaa" } }));
});
