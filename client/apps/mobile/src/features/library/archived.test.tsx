import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { fakeLibrary, libItem, shellWith, sourceLib, yourItem } from "../../test/library";
import { screenReaderProblems } from "../../test/a11y";
import { fakeSync } from "../../test/artifact";
import { fakeClient } from "../../test/source";
import { LibraryScreen } from "./LibraryScreen";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined), deleteItemAsync: jest.fn() },
}));

const byAgent = libItem("a1", { title: "Checkout", status: "archived", archived_by: { agent: "codex", at: Date.now() - 60_000 } });
const byYou = libItem("a2", { title: "Sketch", status: "archived" });

async function open(rows = [byAgent, byYou], offline = false) {
  const sync = fakeSync();
  if (offline) sync.getState().connection = "offline";
  const library = fakeLibrary({ libs: [sourceLib("home", rows)] });
  const { client, call } = fakeClient({ "thread-status": {}, "archived-seen": {} });
  const { Wrapper, toast } = shellWith(library, undefined, { home: { client, sync } });
  const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
  await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
  return { library, call, toast };
}

describe("Archived on the phone", () => {
  beforeEach(() => void jest.useFakeTimers());
  afterEach(() => void jest.useRealTimers());

  it.each(["canvas", "upload", "post"])("archives your %s from its row and Undo brings it back", async (kind) => {
    const item = kind === "post" ? libItem("a3") : yourItem("a3", { kind, title: "Plan" });
    const { library, call, toast } = await open([item]);
    await fireEvent(screen.getByTestId("row-a3"), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Archive" }));
    expect(call).toHaveBeenCalledWith("thread-status", { params: { id: "a3" }, body: { status: "archived" } });
    expect(library.removed).toHaveBeenCalledWith("home", "a3");
    expect(toast).toHaveBeenCalledWith("Archived", expect.any(Function));
    await act(async () => (toast.mock.calls[0]![1] as () => void)());
    expect(call).toHaveBeenCalledWith("thread-status", { params: { id: "a3" }, body: { status: "active" } });
    expect(library.returned).toHaveBeenCalledWith("home", "a3");
    expect(toast).toHaveBeenCalledTimes(1);
  });

  it("restores a row you archived and offers Undo", async () => {
    const { call, toast } = await open();
    await fireEvent(screen.getByTestId("row-a2"), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Restore" }));
    expect(call).toHaveBeenCalledWith("thread-status", { params: { id: "a2" }, body: { status: "active" } });
    expect(toast).toHaveBeenCalledWith("Restored", expect.any(Function));
    await act(async () => (toast.mock.calls[0]![1] as () => void)());
    expect(call).toHaveBeenCalledWith("thread-status", { params: { id: "a2" }, body: { status: "archived" } });
  });

  it("does not offer Archive on a received copy", async () => {
    await open([libItem("c1", { author: "shared", shared_url: "https://home.example/s/slug-1" })]);
    await fireEvent(screen.getByTestId("row-c1"), "longPress");
    expect(screen.getByRole("menuitem", { name: /Copy id/ })).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: /Archive|Restore/ })).toBeNull();
  });

  it("needs a connection to archive a saved row when the library cannot reach its source", async () => {
    const row = yourItem("a3", { kind: "canvas" });
    const { library, call, toast } = await open([row]);
    await act(() => library.emit({ libs: [sourceLib("home", [row], { reachable: false })] }));
    await fireEvent(screen.getByTestId("row-a3"), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Archive" }));
    expect(toast).toHaveBeenCalledWith("You need a connection to do that.");
    expect(call).not.toHaveBeenCalledWith("thread-status", expect.anything());
    expect(library.removed).not.toHaveBeenCalled();
  });

  it("needs a connection to restore an archived row", async () => {
    const { library, call, toast } = await open([byAgent], true);
    await fireEvent.press(screen.getByRole("button", { name: "Restore Checkout" }));
    expect(toast).toHaveBeenCalledWith("You need a connection to do that.");
    expect(call).not.toHaveBeenCalledWith("thread-status", expect.anything());
    expect(library.returned).not.toHaveBeenCalled();
  });

  it("says which agent archived a row, and one tap brings it back", async () => {
    const { library, call, toast } = await open();
    expect(screen.getByText("Archived by Codex · 1m")).toBeTruthy();
    expect(screen.queryByTestId("archived-a2")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Restore Checkout" }));
    expect(call).toHaveBeenCalledWith("thread-status", { params: { id: "a1" }, body: { status: "active" } });
    expect(library.returned).toHaveBeenCalledWith("home", "a1");
    expect(toast.mock.calls[0]![0]).toBe("Restored");
  });

  it("tells the source which rows an agent archived were on screen", async () => {
    const { call } = await open();
    const list = screen.getByTestId("library");
    const rows = (list.props.data as { kind: string }[]).filter((r) => r.kind === "item").map((item) => ({ item }));
    await act(async () => (list.props.onViewableItemsChanged as (e: object) => void)({ viewableItems: rows }));
    await act(() => jest.advanceTimersByTimeAsync(1000));
    expect(call).toHaveBeenCalledWith("archived-seen", { body: { rows: [{ id: "a1", at: byAgent.archived_by!.at }] } });
  });
});
