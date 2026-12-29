// The library by date, as everybody who never chose sees it: the screen on the real store.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { FlatList } from "react-native";
import { LIBRARY_ROWS, ROWS_NOW } from "@cadenza/app-state/test/libraryRows";
import { screenReaderProblems } from "../../test/a11y";
import { calmLibrary, quiet } from "../../test/calmLibrary";
import { libItem } from "../../test/library";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));
jest.mock("./useScrollKeep", () => jest.requireActual<typeof import("../../test/drawAllRows")>("../../test/drawAllRows").drawAllRows());

beforeEach(() => void jest.useFakeTimers({ now: ROWS_NOW }));
afterEach(() => void jest.useRealTimers());

const setup = () => calmLibrary([...LIBRARY_ROWS], { by: "kept" });
/** The headings and rows, top to bottom. */
const lines = () => screen.getAllByTestId(/^(row-a\d+|day-.*)$/).map((el) => String(el.props.testID).replace(/^row-|home\//, ""));
const under = (key: string) => {
  const all = lines();
  const from = all.indexOf(`day-${key}`) + 1;
  const end = all.findIndex((l, i) => i >= from && l.startsWith("day-"));
  return all.slice(from, end < 0 ? undefined : end);
};

describe("the library by date", () => {
  it("shows what needs you, Starred, then the days, five rows each", async () => {
    await setup();
    expect(under("d:need")).toEqual(["a0", "a4", "a9", "a17", "a27"]);
    expect(under("d:today")).toEqual(["a1", "a2", "a3", "a5", "a6"]);
    for (const name of [/^Needs you/, /^Today/, /^Yesterday/, /^Last 7 days/, /^November 2026/])
      expect(screen.getByRole("header", { name })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: /^Show 1 more in Needs you/ }));
    await act(async () => undefined);
    expect(under("d:need")).toHaveLength(6);
  });

  it("ends Needs you with a line to the filter when more needs you than is there", async () => {
    const asking = Array.from({ length: 8 }, (_, i) => libItem(`a${i}`, { needs_you: true, updated_at: ROWS_NOW - i }));
    const { server, store } = await calmLibrary(asking, { by: "kept", pageSize: 5 });
    // One more needs you, further down than the rows that came.
    server.put("a8", { needs_you: true, updated_at: ROWS_NOW - 9 });
    server.meanwhile = () => (server.fail = server.asked.at(-1)?.need ? new Error("cut") : undefined);
    await quiet(store);
    server.meanwhile = server.fail = undefined;
    expect(screen.queryByRole("button", { name: /^Show all/ })).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Show 3 more in Needs you" }));
    await act(async () => undefined);
    const toTop = jest.spyOn(FlatList.prototype, "scrollToOffset");
    await fireEvent.press(screen.getByRole("button", { name: "Show all 9 in Needs you" }));
    await act(async () => undefined);
    expect(store.getState().filter.need).toBe(true);
    expect(toTop).toHaveBeenCalledWith({ offset: 0, animated: false });
    expect(screen.queryByRole("button", { name: /^Show all/ })).toBeNull();
  });

  it("leaves a row that changed where it is, until you tap Show", async () => {
    const { server, store } = await setup();
    const before = lines();
    server.put("a7", { updated_at: ROWS_NOW + 1, posts: 2, unread: true });
    await quiet(store);
    expect(lines()).toEqual(before);
    expect(screen.getByTestId("new-pill")).toHaveProp("accessibilityLabel", "1 update. Show it.");
    await fireEvent.press(screen.getByTestId("new-pill"));
    await act(async () => undefined);
    expect(under("d:today")[0]).toBe("a7");
    expect(screen.queryByTestId("new-pill")).toBeNull();
  });

  it("keeps its order when you come back from an artifact", async () => {
    const { server, store, view, ui, Wrapper } = await setup();
    const before = lines();
    await view.unmount();
    server.put("a7", { updated_at: ROWS_NOW + 1, unread: true });
    await quiet(store);
    await render(ui, { wrapper: Wrapper });
    await act(async () => undefined);
    expect(lines()).toEqual(before);
  });
});
