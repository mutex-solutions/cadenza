// The files of a note while somebody types on a phone held upright: one line where there is little room for the text.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, render, screen, waitFor } from "@testing-library/react-native";
import { Dimensions, Platform, StyleSheet } from "react-native";
import { SafeAreaInsetsContext } from "react-native-safe-area-context";
import { ApiError, uploadFiles } from "@cadenza/app-transport";
import { pickFiles, readFiles } from "../../native/files";
import { fakeKeyboard } from "../../test/keyboard";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { HOME, source } from "../../test/noteSource";
import { shellOf } from "../../test/shellSources";
import { tap } from "../../test/tap";
import { NoteScreen } from "./NoteScreen";

jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<typeof import("@cadenza/app-transport")>("@cadenza/app-transport"),
  uploadFiles: jest.fn(),
}));

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));

const initialWindow = Dimensions.get("window");
let keyboard: ReturnType<typeof fakeKeyboard>;
beforeEach(() => {
  jest.useFakeTimers();
  notePage.reset();
  noteMocks.reset();
  keyboard = fakeKeyboard();
});
afterEach(() => {
  keyboard.restore();
  jest.restoreAllMocks();
  jest.useRealTimers();
  Dimensions.set({ window: initialWindow });
});

const FOLD = { os: "android", width: 475, height: 751, top: 28, bottom: 24, keyboard: 350, fontScale: 1 };
const SMALL = { ...FOLD, width: 360, height: 565, top: 24, keyboard: 275 };
const TEXT = "Draft\none\ntwo\nthree";
const pdf = (i: number) => ({ sha256: String(i).repeat(64), name: `${i}.pdf`, type: "application/pdf", size: 3 });

async function open(phone: typeof FOLD, pdfs: number) {
  jest.replaceProperty(Platform, "OS", phone.os as "android" | "ios");
  Dimensions.set({ window: { width: phone.width, height: phone.height, scale: 2.625, fontScale: phone.fontScale } });
  const s = source();
  s.server.note("t1", "Draft");
  s.server.notes.get("t1")!.versions[0]!.files = Array.from({ length: pdfs }, (_, i) => pdf(i));
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.place.client });
  await render(
    <SafeAreaInsetsContext.Provider value={{ top: phone.top, bottom: phone.bottom, left: 0, right: 0 }}>
      <NoteScreen at={{ place: HOME.id, artifactId: "t1" }} place={s.place} />
    </SafeAreaInsetsContext.Provider>,
    { wrapper: Wrapper },
  );
  await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
  await act(() => notePage.type(TEXT));
  return s;
}

const names = () => screen.queryAllByText(/\.pdf$/).map((t) => t.props.children as string);
const line = () => screen.queryByTestId("note-files-line")?.props.children as string | undefined;
const turn = (width: number, height: number) => act(() => Dimensions.set({ window: { ...Dimensions.get("window"), width, height } }));
const later = (ms: number) => act(async () => jest.advanceTimersByTimeAsync(ms));

it.each([
  ["the cover of a Fold", FOLD],
  ["360 × 565", SMALL],
  ["360 × 565 with large text", { ...SMALL, fontScale: 2 }],
])("gives the room of the files to the text on %s, and Show brings them back", async (_, phone) => {
  await open(phone, 4);
  const editor = screen.getByTestId("note-editor");
  expect(names()).toHaveLength(4);
  await keyboard.show(phone.keyboard);
  expect(names()).toEqual([]);
  expect(line()).toBe("4 files");
  // Every other bar stays.
  for (const id of ["note-back", "note-meta", "note-toolbar-on-keyboard"]) expect(screen.getByTestId(id)).toBeTruthy();

  expect(notePage.blurs).toBe(0);
  await later(1000);
  await tap(screen.getByLabelText("Show 4 files. This hides the keyboard."));
  expect(notePage.blurs).toBe(1);
  await keyboard.hide();
  expect(line()).toBeUndefined();
  expect(names()).toEqual(["0.pdf", "1.pdf", "2.pdf", "3.pdf"]);
  await later(1000);
  await tap(screen.getByLabelText("Remove 1.pdf"));
  expect(names()).toEqual(["0.pdf", "2.pdf", "3.pdf"]);
  await keyboard.show(phone.keyboard);
  expect(line()).toBe("3 files");
  // The same editor all along, with its words: a new one would lose the caret.
  expect(screen.getByTestId("note-editor")).toBe(editor);
  expect(notePage.text).toBe(TEXT);
  expect(notePage.got.filter((m) => m.type === "open")).toHaveLength(1);
});

it("keeps the files whole through a turn to the side and back with the keyboard up", async () => {
  const s = await open(FOLD, 4);
  await keyboard.show(FOLD.keyboard);
  await turn(751, 475);
  // On its side the text has everything, as before.
  expect([line(), screen.queryByTestId("note-back"), screen.queryByTestId("note-toolbar-on-keyboard")]).toEqual([undefined, null, null]);
  await turn(475, 751);
  expect(line()).toBe("4 files");
  await keyboard.hide();
  expect(names()).toHaveLength(4);
  await later(10_000);
  expect(s.server.saves().at(-1)).toMatchObject({ title: "Draft", body: "one\ntwo\nthree", files: [0, 1, 2, 3].map(pdf) });
});

it.each([
  ["a big phone with four files", { ...FOLD, width: 411, height: 891, keyboard: 320 }, 4],
  ["the cover of a Fold with one file", FOLD, 1],
  ["a phone of 360 × 800 with one file", { ...FOLD, width: 360, height: 800, top: 24, keyboard: 300 }, 1],
  ["a tablet with ten files", { ...FOLD, width: 800, height: 1280, keyboard: 300 }, 10],
  ["an iPhone", { ...FOLD, os: "ios" }, 4],
])("keeps the list on %s", async (_, phone, files) => {
  await open(phone, files);
  await keyboard.show(phone.keyboard);
  expect(names()).toHaveLength(files);
  expect(line()).toBeUndefined();
});

it("says one file in the singular", async () => {
  await open(SMALL, 1);
  await keyboard.show(SMALL.keyboard);
  expect(line()).toBe("1 file");
  expect(screen.getByLabelText("Show 1 file. This hides the keyboard.")).toBeTruthy();
});

it("goes to one line also when only the measured room is too small", async () => {
  const phone = { ...FOLD, width: 411, height: 891, keyboard: 320 };
  await open(phone, 4);
  await keyboard.show(phone.keyboard);
  const measured = (height: number) => act(() => screen.getByTestId("note-editor").props.onLayout({ nativeEvent: { layout: { height } } }));
  await measured(100);
  expect(names()).toHaveLength(4);
  await measured(99);
  expect(line()).toBe("4 files");
  await keyboard.hide();
  expect(names()).toHaveLength(4);
});

it("says in the one line that files are uploading, and that one was not added", async () => {
  await open(FOLD, 4);
  await keyboard.show(FOLD.keyboard);
  await later(1000);
  let fail: (e: Error) => void = () => undefined;
  jest.mocked(pickFiles).mockResolvedValue([]);
  jest.mocked(readFiles).mockResolvedValue([{ name: "plan.pdf", type: "application/pdf", data: { size: 10 } as Blob }]);
  jest.mocked(uploadFiles).mockReturnValue(new Promise((_, no) => (fail = no)));
  await tap(screen.getByTestId("note-attach"));
  await later(100);
  expect(line()).toBe("Uploading 1… · 4 files");
  await act(async () => fail(new ApiError("offline", "No answer", 0)));
  expect(line()).toBe("Not added · 4 files");
  expect(screen.getByText("The server didn't respond. Add it again.")).toBeTruthy();
  expect(StyleSheet.flatten(screen.getByTestId("note-messages").props.style)).toEqual({ flexGrow: 0, flexShrink: 0 });
});

it("never lets the text shrink to nothing: Android takes the focus from a view without a size, and what is typed is lost", async () => {
  await open({ ...SMALL, fontScale: 2 }, 4);
  await keyboard.show(SMALL.keyboard);
  expect(screen.getByTestId("note-editor")).toHaveStyle({ minHeight: 1 });
});
