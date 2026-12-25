import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient } from "../../test/source";
import { LibraryScreen } from "./LibraryScreen";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined), deleteItemAsync: jest.fn() },
}));

const byAgent = libItem("a1", { title: "Checkout", status: "archived", archived_by: { agent: "codex", at: Date.now() - 60_000 } });
const byYou = libItem("a2", { title: "Sketch", status: "archived" });

async function open() {
  const library = fakeLibrary({ libs: [sourceLib("home", [byAgent, byYou])] });
  const { client, call } = fakeClient({ "thread-status": {}, "archived-seen": {} });
  const { Wrapper, toast } = shellWith(library, undefined, { home: { client } });
  const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
  await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
  return { library, call, toast };
}

describe("Archived on the phone", () => {
  beforeEach(() => void jest.useFakeTimers());
  afterEach(() => void jest.useRealTimers());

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
