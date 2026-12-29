// What the library says after a pull, and beside a draft a search found.
import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, within } from "@testing-library/react-native";
import { EMPTY_FILTER, type SourcesLibraryState } from "@cadenza/app-state";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { fakeClient } from "../../test/source";
import { LibraryScreen } from "./LibraryScreen";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));

const items = [libItem("a1", { title: "Checkout" })];

async function setup(state: Partial<SourcesLibraryState>, conns: Record<string, unknown> = {}) {
  const library = fakeLibrary(state);
  const { Wrapper } = shellWith(library, undefined, conns);
  const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
  await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
  return library;
}

describe("a pull", () => {
  async function pulled(end: Partial<SourcesLibraryState>) {
    const library = await setup({ libs: [sourceLib("home", items), sourceLib("work", [])] });
    await act(async () => library.emit({ refreshing: true, error: null }));
    expect(screen.getByText("Checking…")).toBeTruthy();
    await act(async () => library.emit(end));
    await act(async () => library.emit({ refreshing: false }));
  }

  it("that reached every source ends with Up to date", async () => {
    await pulled({});
    expect(screen.getByText("Up to date")).toBeTruthy();
  });
  it("that could not reach a source says so, never Up to date", async () => {
    await pulled({ libs: [sourceLib("home", items, { reachable: false }), sourceLib("work", [])] });
    expect(screen.queryByText("Up to date")).toBeNull();
    expect(within(screen.getByTestId("library-head")).getByText("Can't reach home.")).toBeTruthy();
    expect(screen.getByTestId("offline-line")).toHaveTextContent("Can't reach home.");
  });
  it("that a server answered with an error is not Up to date", async () => {
    await pulled({ error: "Something broke." });
    expect(screen.queryByText("Up to date")).toBeNull();
    expect(screen.getAllByText("Something broke.").length).toBeGreaterThan(0);
  });
  it("while signed out of every source is not Up to date", async () => {
    const out = [sourceLib("home", [], { signedIn: false }), sourceLib("work", [], { signedIn: false })];
    await pulled({ libs: out, allLibs: out });
    expect(screen.queryByText("Up to date")).toBeNull();
  });
});

it("a source that goes away says so at the foot: nothing above the rows changes, and the last row has room", async () => {
  const at = (reachable: boolean) => ({ libs: [sourceLib("home", items, { reachable })] });
  const library = await setup(at(true));
  const head = () => JSON.stringify(screen.getByTestId("library-head"), (k, v: unknown) => (k === "parent" ? undefined : v));
  const words = () =>
    within(screen.getByTestId("library-head"))
      .queryAllByText(/./)
      .map((t) => t.props.children as unknown);
  const before = [words().length, head().length];
  await act(async () => library.emit(at(false)));
  const line = screen.getByTestId("offline-line");
  expect(line).toHaveTextContent("Can't reach home.");
  expect([words().length, head().length]).toEqual(before);
  await fireEvent(line.parent!, "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 366, height: 40 } } });
  expect(screen.getByTestId("library-end")).toHaveStyle({ paddingBottom: 68 });
  await act(async () => library.emit(at(true)));
  expect(screen.queryByTestId("offline-line")).toBeNull();
  expect(screen.getByTestId("library-end")).toHaveStyle({ paddingBottom: 68 });
});

it("Try again beside it asks again without the line of a pull, which would move the rows", async () => {
  const library = await setup({ libs: [sourceLib("home", items, { reachable: false })] });
  await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
  expect(library.reload).toHaveBeenCalledTimes(1);
  expect(library.refresh).not.toHaveBeenCalled();
});

describe("a search that finds only a draft", () => {
  const drafts = [{ id: "d1", title: "Trip notes", updated_at: 1 }];
  const conns = () => ({ home: { signedIn: true, client: fakeClient({ drafts: { drafts }, shared: { items: [] } }).client } });
  const found = (q: string) => ({ libs: [sourceLib("home", [])], filter: { ...EMPTY_FILTER, q } });

  it("shows the draft, and never Nothing matches beside it", async () => {
    await setup(found("trip"), conns());
    expect(await screen.findByText("Trip notes")).toBeTruthy();
    expect(screen.queryByText(/^Nothing matches/)).toBeNull();
  });
  it("says Nothing matches once no draft matches either", async () => {
    const library = await setup(found("trip"), conns());
    await screen.findByText("Trip notes");
    await act(async () => library.emit({ filter: { ...EMPTY_FILTER, q: "zzz" } }));
    expect(screen.queryByText("Trip notes")).toBeNull();
    expect(screen.getByText("Nothing matches “zzz”.")).toBeTruthy();
  });
  it("still says when the source can't be reached", async () => {
    await setup({ ...found("trip"), libs: [sourceLib("home", [], { reachable: false })] }, conns());
    expect(await screen.findByText("Trip notes")).toBeTruthy();
    expect(screen.getByText("Can't reach home.")).toBeTruthy();
  });
});

it("a search that finds only a draft on one source still says which other source is away", async () => {
  const drafts = { drafts: [{ id: "d1", title: "Trip notes", updated_at: 1 }] };
  const conns = { work: { signedIn: true, client: fakeClient({ drafts, shared: { items: [] } }).client } };
  const libs = [sourceLib("home", [], { reachable: false }), sourceLib("work", [])];
  await setup({ libs, filter: { ...EMPTY_FILTER, q: "trip" } }, conns);
  expect(await screen.findByText("Trip notes")).toBeTruthy();
  expect(screen.getByTestId("offline-line")).toHaveTextContent("Can't reach home.");
});
