import { beforeEach, expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { EMPTY_FILTER } from "@cadenza/app-state";
import { PHONE } from "../../lib/notes/store";
import { fakeLibrary, shellWith, sourceLib, yourItem } from "../../test/library";
import { noteMocks } from "../../test/noteMocks";
import { fakeClient } from "../../test/source";
import { LibraryScreen } from "./LibraryScreen";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../note/notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);

const yours = { ...EMPTY_FILTER, who: "yours" as const };
const note = { key: "list", text: { title: "Groceries", body: "oat milk", files: [] }, updatedAt: 3 };
beforeEach(() => noteMocks.reset());

async function show(filter = EMPTY_FILTER, mixed = false) {
  const libs = mixed ? [sourceLib("home", [yourItem("a1", { title: "Sketch" })])] : [];
  const library = fakeLibrary({ libs, filter });
  const { client } = fakeClient({ drafts: { drafts: [{ id: "d1", title: "Plan", updated_at: 1 }] }, shared: { items: [] } });
  const { Wrapper } = shellWith(library, undefined, mixed ? { home: { signedIn: true, client, source: libs[0]?.source } } : {});
  const menu = { copyLink: jest.fn(), access: jest.fn() };
  await render(<LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
  return library;
}

it("drops the empty count only while a device note is visible", async () => {
  await show();
  expect(screen.getByRole("header", { name: "Library, 0" })).toBeTruthy();
  await act(async () => noteMocks.notes.of(PHONE).put(note));
  expect(screen.getByText("Groceries")).toBeTruthy();
  expect(screen.getByRole("header", { name: "Library" })).toBeTruthy();
});

it("finds a device note by body under Yours without saying 0 of 0", async () => {
  await noteMocks.notes.of(PHONE).put(note);
  const library = await show({ ...yours, q: "MILK" });
  expect(screen.getByText("Groceries")).toBeTruthy();
  expect(screen.queryByText(/0 of 0/)).toBeNull();
  await act(() => library.setFilter({ ...yours, q: "bread" }));
  expect(screen.queryByText("Groceries")).toBeNull();
  expect(screen.getByRole("header", { name: "Library, 0" })).toBeTruthy();
});

it("keeps source counts and excludes source drafts and pending notes from Yours", async () => {
  await noteMocks.notes.of(PHONE).put(note);
  await noteMocks.notes.of("home").put({ ...note, key: "pending", unsent: true });
  const library = await show(EMPTY_FILTER, true);
  expect(screen.getByTestId("draft-d1")).toBeTruthy();
  expect(screen.getByTestId("note-pending")).toBeTruthy();
  await act(() => library.setFilter(yours));
  expect(screen.getByTestId("note-list")).toBeTruthy();
  expect(screen.getByRole("header", { name: "Library, 1" })).toBeTruthy();
  expect(screen.queryByTestId("draft-d1")).toBeNull();
  expect(screen.queryByTestId("note-pending")).toBeNull();
  await act(() => library.setFilter({ ...yours, star: true }));
  expect(screen.queryByTestId("note-list")).toBeNull();
});
