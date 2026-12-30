import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { EMPTY_FILTER, type LibraryFilter, type SourcesLibraryState } from "@cadenza/app-state";
import { useLibraryView } from "./useLibraryView";

const stateWith = (q: string): SourcesLibraryState => ({
  libs: [],
  allLibs: [],
  loading: false,
  refreshing: false,
  error: null,
  filter: { ...EMPTY_FILTER, q },
});

const CLIENT = { groupBy: "client", folded: new Set<string>() } as const;

describe("useLibraryView search", () => {
  beforeEach(() => {
    jest.useFakeTimers();
  });
  afterEach(() => {
    jest.useRealTimers();
  });

  it("keeps what was typed while the filter catches up with an older search", async () => {
    const setFilter = jest.fn<(f: LibraryFilter) => void>();
    const view = await renderHook((p: { q: string }) => useLibraryView(stateWith(p.q), CLIENT, setFilter), {
      initialProps: { q: "" },
    });
    await act(() => view.result.current.setQuery("Che"));
    await act(() => jest.advanceTimersByTime(250));
    expect(setFilter).toHaveBeenLastCalledWith(expect.objectContaining({ q: "Che" }));
    // Typing goes on before the filter with "Che" comes back.
    await act(() => view.result.current.setQuery("Chec"));
    await view.rerender({ q: "Che" });
    expect(view.result.current.query).toBe("Chec");
    await act(() => jest.advanceTimersByTime(250));
    expect(setFilter).toHaveBeenLastCalledWith(expect.objectContaining({ q: "Chec" }));
  });

  it("follows a search changed from outside the box, as Clear does", async () => {
    const setFilter = jest.fn<(f: LibraryFilter) => void>();
    const view = await renderHook((p: { q: string }) => useLibraryView(stateWith(p.q), CLIENT, setFilter), {
      initialProps: { q: "" },
    });
    await act(() => view.result.current.setQuery("queue"));
    await act(() => jest.advanceTimersByTime(250));
    await view.rerender({ q: "queue" });
    await view.rerender({ q: "" });
    expect(view.result.current.query).toBe("");
  });
});

describe("useLibraryView rows", () => {
  beforeEach(() => {
    jest.useFakeTimers();
  });
  afterEach(() => {
    jest.useRealTimers();
  });

  it("keeps the rows between renders, and moves their times on once a minute", async () => {
    const state = stateWith("");
    const view = await renderHook(() => useLibraryView(state, CLIENT, jest.fn()));
    const { rows, now } = view.result.current;
    await act(() => jest.advanceTimersByTime(5_000));
    await view.rerender(undefined);
    expect(view.result.current.rows).toBe(rows);
    await act(() => jest.advanceTimersByTime(55_000));
    expect(view.result.current.now).toBe(now + 60_000);
    expect(view.result.current.rows).not.toBe(rows);
  });

  it("is one list while something is searched, whatever Group by says", async () => {
    const item = { id: "a1", title: "Plan", updated_at: 1, groups: { client: "m:m1", author: "agents" }, session_id: "s1" };
    const lib = { source: { id: "home", name: "Home", host: "home" }, signedIn: true, reachable: true, items: [item], machines: [] };
    const state = (q: string) => ({ ...stateWith(q), libs: [lib] }) as unknown as SourcesLibraryState;
    const kinds = async (q: string) => {
      const view = await renderHook(() => useLibraryView(state(q), CLIENT, jest.fn()));
      return view.result.current.rows.map((r) => r.kind);
    };
    expect(await kinds("")).toEqual(["group", "session", "item"]);
    expect(await kinds("plan")).toEqual(["item"]);
  });
});
