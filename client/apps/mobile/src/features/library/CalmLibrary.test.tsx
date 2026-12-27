// Five rows then more, old sessions in one line, and rows that stay where they are: the screen on the real store.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { FlatList } from "react-native";
import { ApiError } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { answered, asks, calmLibrary as setup, HOUR, NOW, quiet, session, shown } from "../../test/calmLibrary";
import { yourItem } from "../../test/library";
import { LibraryScreen } from "./LibraryScreen";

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

const press = async (name: string | RegExp) => {
  await fireEvent.press(screen.getByRole("button", { name }));
  await act(async () => undefined);
};

describe("five rows, then more", () => {
  it("shows five of a session, five more in the same place, and closes them again", async () => {
    await setup(session("s1", 12));
    expect(shown()).toEqual(["s1-1", "s1-2", "s1-3", "s1-4", "s1-5"]);
    expect(screen.getByText("12 artifacts")).toBeTruthy();
    await press("Show 5 more in Claude Code shop-web");
    expect(shown()).toHaveLength(10);
    expect(shown()[5]).toBe("s1-6");
    await press("Show 2 more in Claude Code shop-web");
    expect(shown()).toHaveLength(12);
    expect(screen.queryByText(/^Show \d+ more/)).toBeNull();
    await press("Show fewer in Claude Code shop-web");
    expect(shown()).toHaveLength(5);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("brings a session's five newest by itself, and further ones when you ask for them", async () => {
    const { server } = await setup([...session("s1", 8), ...session("s2", 1, {}, 20)], { pageSize: 4 });
    expect(shown().filter((id) => id.startsWith("s1"))).toHaveLength(5);
    expect(screen.getByText("8 artifacts")).toBeTruthy();
    server.asked.length = 0;
    await press(/^Show 3 more in Claude Code/);
    expect(server.asked.some((q) => q.session === "s1")).toBe(true);
    expect(shown().filter((id) => id.startsWith("s1"))).toHaveLength(8);
  });

  it("limits Yours too, but never a search or a filter", async () => {
    const yours = Array.from({ length: 7 }, (_, i) => yourItem(`y-${i + 1}`, { updated_at: NOW - (i + 1) * HOUR }));
    const { server, store } = await setup(yours);
    expect(shown()).toHaveLength(5);
    for (const { id } of yours) server.put(id, asks);
    await quiet(store);
    await press("Needs you, 7");
    expect(shown()).toHaveLength(7);
    expect(screen.queryByText(/^Show/)).toBeNull();
  });

  it("opens the box of the artifact beside the sidebar far enough", async () => {
    const s = await setup(session("s1", 12));
    await s.view.rerender(<LibraryScreen {...s.props} sidebar selected={{ source: "home", id: "s1-7" }} />);
    expect(screen.getByTestId("row-s1-7").props.accessibilityState).toEqual({ selected: true });
    expect(shown()).toHaveLength(10);
    // Fewer keeps the open one in sight.
    await press("Show fewer in Claude Code shop-web");
    expect(shown()).toContain("s1-7");
  });

  it("offers Load more when folded rows leave nothing to scroll to", async () => {
    const { server } = await setup([...session("s1", 6), ...session("s2", 3, {}, 10)], { pageSize: 6 });
    expect(shown().some((id) => id.startsWith("s2"))).toBe(false);
    server.asked.length = 0;
    await press("Load more");
    expect(server.asked.some((q) => q.cursor)).toBe(true);
    expect(shown()).toContain("s2-1");
    expect(screen.queryByTestId("load-more")).toBeNull();
  });
});

describe("old sessions", () => {
  it("fold into one line that opens in place, unless something in them needs you", async () => {
    const old = 80;
    await setup([
      ...session("s1", 1),
      ...session("s2", 2, { unread: true }, old),
      ...session("s3", 1, {}, old),
      ...session("s4", 1, asks, old),
    ]);
    expect(shown()).toEqual(["s1-1", "s4-1"]);
    const line = () => screen.getByRole("header", { name: "Older sessions · 2 · 2 unread" });
    expect(line().props.accessibilityState).toEqual({ expanded: false });
    await fireEvent.press(line());
    expect(line().props.accessibilityState).toEqual({ expanded: true });
    expect(shown()).toEqual(["s1-1", "s4-1"]);
    const folded = screen.getByRole("header", { name: /2 artifacts · 2 unread$/ });
    expect(folded.props.accessibilityState).toEqual({ expanded: false });
    await fireEvent.press(folded);
    expect(shown()).toEqual(["s1-1", "s4-1", "s2-1", "s2-2"]);
    await fireEvent.press(line());
    expect(shown()).toEqual(["s1-1", "s4-1"]);
  });

  it("counts what is loaded with a server that doesn't count sessions", async () => {
    await setup(session("s1", 6, { unread: true }), { old: true });
    expect(screen.getByText("6 artifacts · 6 unread")).toBeTruthy();
    expect(shown()).toHaveLength(5);
  });
});

describe("folding by hand", () => {
  it("a tap on a computer's heading folds it; the heading says what waits; a filter shows every match", async () => {
    await setup([...session("s1", 1, { ...asks, unread: true }), ...session("s2", 2)]);
    const heading = () => screen.getByRole("header", { name: /^vm0, .*2 sessions, 1 unread · 1 needs you$/ });
    expect(heading().props.accessibilityState).toEqual({ expanded: true });
    await fireEvent.press(heading());
    await act(async () => undefined);
    expect(shown()).toEqual([]);
    expect(heading().props.accessibilityState).toEqual({ expanded: false });
    expect(screenReaderProblems()).toEqual([]);
    await press("Needs you, 1");
    expect(shown()).toEqual(["s1-1"]);
    await press("Needs you, 1");
    expect(shown()).toEqual([]);
    await fireEvent.press(heading());
    await act(async () => undefined);
    expect(shown()).toHaveLength(3);
  });
});

describe("rows stay where they are", () => {
  it("until you pull to refresh: an answer and a new version change the row in place", async () => {
    const { server, store } = await setup([...session("s1", 3), ...session("s2", 2, asks, 10)]);
    const before = shown();
    server.put("s2-2", { ...answered, title: "Second version", updated_at: NOW });
    await quiet(store);
    expect(shown()).toEqual(before);
    expect(screen.getByText("Second version")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Needs you, 1" })).toBeTruthy();
    expect(screen.queryByTestId("new-pill")).toBeNull();
    await act(async () => void (await screen.getByTestId("library").props.refreshControl.props.onRefresh()));
    expect(shown()[0]).toBe("s2-2");
  });

  it("also when you come back from an artifact", async () => {
    const { server, store, view, ui, Wrapper } = await setup([...session("s1", 3), ...session("s2", 1, asks, 10)]);
    const before = shown();
    await view.unmount();
    server.put("s2-1", { ...answered, updated_at: NOW });
    await quiet(store);
    await render(ui, { wrapper: Wrapper });
    expect(shown()).toEqual(before);
  });

  it("new artifacts wait behind a button, which sorts and goes to the newest", async () => {
    const to = jest.spyOn(FlatList.prototype, "scrollToIndex").mockImplementation(() => undefined);
    const { server, store } = await setup(session("s1", 3));
    server.rows = [...server.rows, ...session("s9", 2, { updated_at: NOW })];
    await quiet(store);
    expect(shown()).toEqual(["s1-1", "s1-2", "s1-3"]);
    expect(screen.getByRole("header", { name: /^Library, 5/ })).toBeTruthy();
    await press("2 new artifacts. Show them.");
    expect(shown().slice(0, 2).sort()).toEqual(["s9-1", "s9-2"]);
    expect(screen.queryByTestId("new-pill")).toBeNull();
    expect(to).toHaveBeenCalledTimes(1);
    to.mockRestore();
  });

  it("an empty library shows the first artifacts directly", async () => {
    const { server, store } = await setup([]);
    server.rows = session("s1", 1);
    await quiet(store);
    expect(shown()).toEqual(["s1-1"]);
    expect(screen.queryByTestId("new-pill")).toBeNull();
  });

  it("a deleted row leaves at once; a failed reload changes nothing", async () => {
    const { server, store } = await setup(session("s1", 3));
    server.drop("s1-2");
    await quiet(store);
    expect(shown()).toEqual(["s1-1", "s1-3"]);
    server.fail = new ApiError("offline", "Can't reach the Cadenza server.", 0);
    await quiet(store);
    expect(shown()).toEqual(["s1-1", "s1-3"]);
    expect(screen.getByTestId("offline-line")).toBeTruthy();
  });

  it("counts and reads a mention prompt until the owner answers", async () => {
    const { server, store } = await setup(session("s1", 1, { title: "Plan", needs_you: true, review_mentions: true }));
    expect(screen.getByRole("header", { name: "Library, 1, 1 needs you" })).toBeTruthy();
    expect(screen.getByText("Review mentions")).toHaveStyle({ color: "#4C30DB" });
    expect(screen.getByRole("button", { name: /Plan, .*Review mentions/ })).toBeTruthy();
    await press("Needs you, 1");
    server.put("s1-1", { needs_you: false, review_mentions: undefined });
    await quiet(store);
    expect(screen.queryByText("Review mentions")).toBeNull();
    expect(screen.getByRole("button", { name: "Needs you, 0" })).toBeTruthy();
  });

  it("under Needs you an answered row stays as Done, still opens, and zero is said with the filter on", async () => {
    const { server, store, props } = await setup(session("s1", 2, asks));
    await press("Needs you, 2");
    server.put("s1-1", { ...answered, updated_at: NOW });
    await quiet(store);
    expect(shown()).toEqual(["s1-1", "s1-2"]);
    expect(screen.getByRole("button", { name: /^Artifact s1-1, .*Done/ })).toBeTruthy();
    expect(screen.queryByTestId("nothing-needs-you")).toBeNull();
    server.put("s1-2", answered);
    await quiet(store);
    expect(screen.getAllByText("Done")).toHaveLength(2);
    expect(screen.getByTestId("nothing-needs-you")).toHaveTextContent("Nothing needs you.");
    expect(screen.getByRole("button", { name: "Needs you, 0" }).props.accessibilityState).toMatchObject({ selected: true });
    await fireEvent.press(screen.getByTestId("row-s1-1"));
    expect(props.onOpen).toHaveBeenCalledWith("home", "s1-1", undefined);
    await act(async () => void (await screen.getByTestId("library").props.refreshControl.props.onRefresh()));
    expect(shown()).toEqual([]);
  });

  it("a star moves its row at once", async () => {
    const { store } = await setup(session("s1", 3));
    await act(async () => void (await store.star("home", "s1-3", true)));
    expect(shown()).toEqual(["s1-3", "s1-1", "s1-2"]);
  });
});
