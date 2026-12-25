// A page that lands in folded sessions adds no height: the list then goes on by itself, as on the web.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, renderHook, screen } from "@testing-library/react-native";
import { RecentStore } from "@cadenza/app-state";
import { calmLibrary as setup, NOW, session } from "../../test/calmLibrary";
import { libItem, sourceLib } from "../../test/library";
import { useLoadOn } from "./useLoadOn";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));
jest.mock("./useScrollKeep", () => jest.requireActual<typeof import("../../test/drawAllRows")>("../../test/drawAllRows").drawAllRows());

beforeEach(() => {
  jest.useFakeTimers({ now: NOW });
});
afterEach(() => {
  jest.useRealTimers();
});

const settle = () => act(async () => void (await jest.advanceTimersByTimeAsync(100)));

/** One session's rows in pages of six, on a screen 800 high; the end of the list was reached once. */
async function reachEnd(rows: ReturnType<typeof session>, height: number) {
  const s = await setup(rows, { pageSize: 6 });
  const list = screen.getByTestId("library");
  await fireEvent(list, "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 400, height: 800 } } });
  await fireEvent(list, "contentSizeChange", 400, height);
  await settle();
  s.server.asked.length = 0;
  await act(async () => void (await s.store.loadMore("home")));
  await settle();
  return s.server.asked.flatMap((q) => q.cursor ?? []);
}

describe("a page that lands in a folded session", () => {
  it("is followed by the next ones, each asked for once, until all recent work is here", async () => {
    const cursors = await reachEnd(session("s1", 30), 600);
    expect(screen.queryByTestId("load-more")).toBeNull();
    expect(new Set(cursors).size).toBe(cursors.length);
  });
  it("is not followed when the end of the list is far away", async () => {
    expect(await reachEnd(session("s1", 30), 5000)).toHaveLength(1);
    expect(screen.getByTestId("load-more")).toBeTruthy();
  });
  it("is not followed by older work, which waits for you", async () => {
    // Fifty rows an hour apart from 60 hours ago: work counts as recent for 72 hours.
    await reachEnd(session("s1", 50, {}, 55), 600);
    expect(screen.getByTestId("load-more")).toBeTruthy();
  });
});

it("a page of one source does not ask again for another source's page that failed", async () => {
  const loadMore = jest.fn();
  const lib = (id: string, next: string) => {
    const l = sourceLib(id, []);
    return { ...l, view: { next, pages: [libItem("x", { updated_at: NOW })] } as never };
  };
  const { result, rerender } = await renderHook(
    (next: string) => useLoadOn([lib("home", "h1"), lib("work", next)], { rows: 6, shown: true, loadMore }),
    { initialProps: "w1" },
  );
  result.current.onLayout(800);
  result.current.onContentSize(600);
  await rerender("w2");
  await rerender("w3");
  expect(loadMore.mock.calls).toEqual([["work"], ["work"]]);
});

it("the library behind Recently viewed loads no further pages", async () => {
  const recent = new RecentStore({ shelf: { read: async () => null, write: async () => undefined }, now: () => NOW });
  await recent.load();
  recent.show(true);
  const s = await setup(session("s1", 30), { pageSize: 6, recent });
  expect(screen.getByTestId("recent")).toBeTruthy();
  const list = screen.getByTestId("library");
  await fireEvent(list, "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 400, height: 800 } } });
  await fireEvent(list, "contentSizeChange", 400, 600);
  await settle();
  await act(async () => void (await s.store.loadMore("home")));
  await settle();
  // Only the page the test asked for.
  expect(s.server.asked.flatMap((q) => q.cursor ?? [])).toHaveLength(1);
});
