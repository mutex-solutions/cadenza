// What always shows, what leaves at once and which order Back keeps: the library screen on the real store.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { FlatList } from "react-native";
import { ApiError } from "@cadenza/app-transport";
import { secureStore } from "../../native/secureStore";
import { asks, calmLibrary as setup, NOW, quiet, session, shown } from "../../test/calmLibrary";
import { LibraryScreen } from "./LibraryScreen";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));
jest.mock("./useScrollKeep", () => jest.requireActual<typeof import("../../test/drawAllRows")>("../../test/drawAllRows").drawAllRows());

beforeEach(() => {
  jest.useFakeTimers({ now: NOW });
});
afterEach(() => {
  jest.mocked(secureStore.getItemAsync).mockImplementation(async () => null);
  jest.useRealTimers();
});

describe("the calm library", () => {
  it.each(["author", "date"])("keeps the order when you come back from an artifact, grouped by %s", async (by) => {
    jest.mocked(secureStore.getItemAsync).mockImplementation(async (key) => (key === "cadenza.library.groupBy" ? by : null));
    const { server, store, view, ui, Wrapper } = await setup(session("s1", 3), { by: "kept" });
    await quiet(store);
    expect(shown()).toEqual(["s1-1", "s1-2", "s1-3"]);
    await view.unmount();
    server.put("s1-3", { updated_at: NOW });
    server.put("s9-1", { session_id: "s9", updated_at: NOW });
    await quiet(store);
    await render(ui, { wrapper: Wrapper });
    await act(async () => undefined);
    expect(shown()).toEqual(["s1-1", "s1-2", "s1-3"]);
    expect(screen.getByTestId("new-pill")).toBeTruthy();
  });

  it("brings a folded old session into sight when it starts to need you, without moving the others", async () => {
    const { server, store } = await setup([...session("s1", 2), ...session("s2", 1, {}, 80), ...session("s3", 1, {}, 90)]);
    expect(shown()).toEqual(["s1-1", "s1-2"]);
    server.put("s2-1", { ...asks, updated_at: NOW });
    await quiet(store);
    expect(shown()).toContain("s2-1");
    expect(shown().slice(0, 2)).toEqual(["s1-1", "s1-2"]);
  });

  it("under Needs you, an artifact deleted elsewhere leaves at once and doesn't say Done", async () => {
    const { server, store } = await setup(session("s1", 2, asks));
    await fireEvent.press(screen.getByRole("button", { name: "Needs you, 2" }));
    await act(async () => undefined);
    server.drop("s1-1");
    await quiet(store);
    expect(shown()).toEqual(["s1-2"]);
  });

  it("shows the open artifact in the sidebar inside a group you folded", async () => {
    const { view, props } = await setup(session("s1", 3));
    await fireEvent.press(screen.getByRole("header", { name: /^vm0/ }));
    await act(async () => undefined);
    expect(shown()).toEqual([]);
    await view.rerender(<LibraryScreen {...props} sidebar selected={{ source: "home", id: "s1-2" }} />);
    await act(async () => undefined);
    expect(shown()).toContain("s1-2");
    // The module keeps folds between tests: open it again.
    await fireEvent.press(screen.getByRole("header", { name: /^vm0/ }));
    await act(async () => undefined);
  });

  it("Show shows the newest artifact also inside a group you folded, until you tap a heading", async () => {
    const to = jest.spyOn(FlatList.prototype, "scrollToIndex").mockImplementation(() => undefined);
    const { server, store } = await setup(session("s1", 2));
    const fold = async () => {
      await fireEvent.press(screen.getByRole("header", { name: /^vm0/ }));
      await act(async () => undefined);
    };
    await fold();
    server.put("s1-3", { session_id: "s1", updated_at: NOW });
    await quiet(store);
    await fireEvent.press(screen.getByTestId("new-pill"));
    expect(shown()).toEqual(["s1-3"]);
    expect(to).toHaveBeenCalledTimes(1);
    to.mockRestore();
    await fold();
    expect(shown()).toHaveLength(3);
    await fold();
    expect(shown()).toEqual([]);
    await fold();
  });

  it("keeps Show 5 more after it failed offline, so you can tap it again", async () => {
    const { server } = await setup(session("s1", 12), { pageSize: 5 });
    server.fail = new ApiError("offline", "Can't reach the Cadenza server.", 0);
    const more = () => screen.getByRole("button", { name: "Show 5 more in Claude Code shop-web" });
    await fireEvent.press(more());
    await act(async () => undefined);
    expect(screen.getByTestId("offline-line")).toBeTruthy();
    server.fail = undefined;
    await fireEvent.press(more());
    await act(async () => undefined);
    expect(shown()).toHaveLength(10);
    expect(screen.queryByTestId("offline-line")).toBeNull();
  });

  it("gives the list the same empty array on each render under a filter that matches nothing", async () => {
    const { server, store, view, props } = await setup(session("s1", 1, asks));
    await fireEvent.press(screen.getByRole("button", { name: "Needs you, 1" }));
    server.drop("s1-1");
    await act(async () => void (await store.refresh()));
    const draws = jest.spyOn(FlatList.prototype, "render");
    const data = () => (draws.mock.contexts.at(-1) as unknown as FlatList).props.data;
    await view.rerender(<LibraryScreen {...props} />);
    const before = data();
    expect(before).toEqual([]);
    await view.rerender(<LibraryScreen {...props} />);
    expect(data()).toBe(before);
    draws.mockRestore();
  });

  it("shows the open artifact in the sidebar when its row wasn't loaded", async () => {
    await setup([...session("s1", 4), ...session("s2", 4, {}, 20)], {
      pageSize: 4,
      props: { sidebar: true, selected: { source: "home", id: "s2-4" } },
    });
    await act(async () => undefined);
    expect(shown()).toContain("s2-4");
  });
});
