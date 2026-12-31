// The note while it is written on a phone on its side: what the keyboard leaves of the page is for the text.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { Dimensions, Platform, StyleSheet } from "react-native";
import { SafeAreaInsetsContext } from "react-native-safe-area-context";
import { fakeKeyboard } from "../../test/keyboard";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { HOME, source } from "../../test/noteSource";
import { shellOf } from "../../test/shellSources";
import { NoteScreen } from "./NoteScreen";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));

const initialWindow = Dimensions.get("window");
let keyboard: ReturnType<typeof fakeKeyboard>;
beforeEach(() => {
  notePage.reset();
  noteMocks.reset();
  keyboard = fakeKeyboard();
});
afterEach(() => {
  keyboard.restore();
  jest.restoreAllMocks();
  Dimensions.set({ window: initialWindow });
});

interface Phone {
  os: "android" | "ios";
  width: number;
  height: number;
  top: number;
  bottom: number;
  keyboard: number;
  fontScale?: number;
}
// A Pixel 6a as measured on its side (the safe area from 74 to 1017 px, the keyboard from 394, 2.625 px a point).
const PIXEL: Phone = { os: "android", width: 914, height: 411, top: 28, bottom: 24, keyboard: 237 };
const IPHONE: Phone = { os: "ios", width: 874, height: 402, top: 0, bottom: 21, keyboard: 229 };

async function open(phone: Phone, level = 2, pdfs = 0) {
  jest.replaceProperty(Platform, "OS", phone.os);
  const { width, height, fontScale = 1 } = phone;
  Dimensions.set({ window: { width, height, scale: 2.625, fontScale } });
  const s = source(level);
  const artifactId = pdfs ? "t1" : undefined;
  if (artifactId) {
    s.server.note(artifactId, "Draft");
    s.server.notes.get(artifactId)!.versions[0]!.files = Array.from({ length: pdfs }, (_, i) => ({
      sha256: String(i).repeat(64),
      name: `${i}.pdf`,
      type: "application/pdf",
      size: 3,
    }));
  }
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client: s.place.client });
  await render(
    <SafeAreaInsetsContext.Provider value={{ top: phone.top, bottom: phone.bottom, left: 0, right: 0 }}>
      <NoteScreen at={{ place: HOME.id, artifactId }} place={s.place} />
    </SafeAreaInsetsContext.Provider>,
    { wrapper: Wrapper },
  );
  await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
}

const bars = () => ({
  title: !!screen.queryByTestId("note-back"),
  place: !!screen.queryByTestId("note-meta"),
  tools: !!(screen.queryByTestId("note-toolbar") ?? screen.queryByTestId("note-toolbar-on-keyboard")),
});
const ALL = { title: true, place: true, tools: true };
const NONE = { title: false, place: false, tools: false };

it("leaves only the text above the keyboard of an Android phone on its side", async () => {
  await open(PIXEL);
  const editor = screen.getByTestId("note-editor");
  expect(bars()).toEqual(ALL);
  await keyboard.show(PIXEL.keyboard);
  expect(bars()).toEqual(NONE);
  // The same editor all along: a new one would lose the caret and with it the keyboard.
  expect(screen.getByTestId("note-editor")).toBe(editor);
  expect(notePage.got.filter((m) => m.type === "open")).toHaveLength(1);
  await keyboard.hide();
  expect(bars()).toEqual(ALL);
});

it.each([
  ["a phone with only 238 points left", { ...PIXEL, width: 360, height: 640, keyboard: 350 }],
  ["a small phone", { ...PIXEL, width: 360, height: 640, keyboard: 300 }],
  ["a small phone with large text", { ...PIXEL, width: 360, height: 640, keyboard: 300, fontScale: 2 }],
])("keeps every bar on %s held upright", async (_, phone) => {
  await open(phone);
  await keyboard.show(phone.keyboard);
  expect(bars()).toEqual(ALL);
  expect(StyleSheet.flatten(screen.getByTestId("note-messages").props.style)).toEqual({ flexGrow: 0, flexShrink: 0 });
});

it.each([
  ["an iPhone on its side", IPHONE],
  ["an iPhone held upright", { ...IPHONE, width: 402, height: 874, top: 62, bottom: 34, keyboard: 336 }],
  ["an iPad mini on its side with large text", { ...IPHONE, width: 1133, height: 744, top: 24, bottom: 20, keyboard: 420, fontScale: 2 }],
])("keeps every bar on %s, and messages as they are", async (_, phone) => {
  noteMocks.flags.set("cadenza.notes.start", "level");
  await open(phone, 4);
  for (const height of [phone.keyboard, 0]) {
    await (height ? keyboard.show(height) : keyboard.hide());
    expect(bars()).toEqual(ALL);
    expect(StyleSheet.flatten(screen.getByTestId("note-meta").props.style)).not.toHaveProperty("display");
    expect(screen.getByTestId("note-notice")).toBeTruthy();
    expect(screen.queryByTestId("note-messages")).toBeNull();
  }
});

it.each([PIXEL, IPHONE])("asks the page to keep the caret in sight on Android only: $os", async (phone) => {
  await open(phone);
  expect(notePage.got.find((m) => m.type === "open")).toMatchObject({ caretStays: phone.os === "android" });
});

it("lets a message above the text take only what three lines leave, and be scrolled", async () => {
  noteMocks.flags.set("cadenza.notes.start", "level");
  await open(PIXEL, 4);
  expect(await screen.findByTestId("note-notice")).toBeTruthy();
  await keyboard.show(PIXEL.keyboard);
  const messages = screen.getByTestId("note-messages");
  expect(messages).toHaveStyle({ maxHeight: 411 - 28 - 24 - 237 - 100 });
  expect(messages.props.scrollEnabled).toBe(true);
  expect(screen.getByTestId("note-notice")).toBeTruthy();
});

const TABLET = { ...PIXEL, width: 960, height: 540, keyboard: 184 };

it.each([1, 2])("keeps three lines beside four PDFs at text scale %d and restores the files", async (fontScale) => {
  await open({ ...TABLET, fontScale }, 2, 4);
  const editor = screen.getByTestId("note-editor");
  const files = () => screen.queryAllByText(/\.pdf$/);
  expect(files()).toHaveLength(4);
  await act(() => notePage.type("Draft\none\ntwo\nthree"));
  await keyboard.show(TABLET.keyboard);
  const cover = StyleSheet.flatten(screen.getByTestId("above-keyboard").props.style).paddingBottom;
  const left = TABLET.height - TABLET.top - TABLET.bottom - cover;
  const rows = files().length;
  const occupied = (bars().title ? 140 : 0) + (rows ? 12 + rows * 46 + (rows - 1) * 6 : 0);
  const messages = StyleSheet.flatten(screen.getByTestId("note-messages").props.style).maxHeight ?? 0;
  expect(editor).toHaveStyle({ flex: 1 });
  expect(left - occupied - messages).toBeGreaterThanOrEqual(100 * fontScale);
  expect(bars()).toEqual(NONE);
  expect(rows).toBe(0);
  const turn = (width: number, height: number) => act(() => Dimensions.set({ window: { ...Dimensions.get("window"), width, height } }));
  await turn(540, 960);
  expect(bars()).toEqual(ALL);
  expect(files()).toHaveLength(4);
  await turn(960, 540);
  expect(bars()).toEqual(NONE);
  expect(files()).toHaveLength(0);
  await keyboard.hide();
  expect(bars()).toEqual(ALL);
  expect(files()).toHaveLength(4);
  expect(screen.getByTestId("note-editor")).toBe(editor);
  expect(notePage.text).toBe("Draft\none\ntwo\nthree");
  expect(notePage.got.filter((m) => m.type === "open")).toHaveLength(1);
});

it("uses the editor's measured room when a bar wraps or a message grows", async () => {
  await open(TABLET, 2, 1);
  await keyboard.show(TABLET.keyboard);
  const editor = screen.getByTestId("note-editor");
  const measure = (height: number) => fireEvent(editor, "layout", { nativeEvent: { layout: { height } } });
  await measure(100);
  expect(bars()).toEqual(ALL);
  await measure(99);
  expect(bars()).toEqual(NONE);
  await measure(304);
  expect(bars()).toEqual(NONE);
  await keyboard.hide();
  expect(bars()).toEqual(ALL);
  await keyboard.show(TABLET.keyboard);
  expect(bars()).toEqual(ALL);
});
