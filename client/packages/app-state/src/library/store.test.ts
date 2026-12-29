import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { LibraryPage } from "@cadenza/app-transport/api";
import { createClient } from "@cadenza/app-transport";
import { fakeFetch, libraryItem as item } from "@cadenza/app-transport/test/fakes";
import { NO_FILTERS } from "./filters.ts";
import { buildSections } from "./sections.ts";
import { toShow } from "./spots.ts";
import { LibraryStore } from "./store.ts";
import { stillReading } from "./view.ts";

const counts = { total: 3, matching: 3, needs_you: 0, starred: 0, clients: [], agents: [], authors: [] };

function setup(pages: (q: URLSearchParams) => LibraryPage | { status: number; body: unknown }) {
  const f = fakeFetch({
    "GET /api/v1/library": (c) => {
      const r = pages(new URL(c.url, "http://x").searchParams);
      return "items" in r ? { body: r } : r;
    },
    "POST /api/v1/artifacts/a/star": () => ({ status: 200 }),
    "DELETE /api/v1/artifacts/a/star": () => ({ status: 500, body: { error: { kind: "internal", message: "boom" } } }),
  });
  const store = new LibraryStore({ client: createClient({ fetch: f.fetch }), pageSize: 2, debounceMs: 10 });
  const queries = () =>
    f.calls
      .filter((c) => c.url.startsWith("/api/v1/library"))
      .map((c) =>
        [...new URL(c.url, "http://x").searchParams]
          .map((p) => p.join("="))
          .sort()
          .join("&"),
      );
  return { store, f, queries };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("LibraryStore", () => {
  it("keeps unchanged rows across refreshes without announcing an empty supplement", async () => {
    let grants = 1;
    const { store } = setup(() => ({ items: [item("a"), item("b", { access: { mode: "all", grants } })], as_of: 1 }));
    await store.reload();
    const before = store.getState().items;
    const updates = vi.fn();
    store.subscribe(updates);
    grants++;
    await store.reload();
    const after = store.getState().items;
    expect.soft(after[0]).toBe(before[0]);
    expect(after[1]?.access?.grants).toBe(2);
    expect(updates).toHaveBeenCalledTimes(2);
  });

  it("never keeps a system's own text as its error", async () => {
    const log = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    const { f } = setup(() => ({ items: [], as_of: 1 }));
    const client = createClient({ fetch: f.fetch });
    vi.spyOn(client, "call").mockRejectedValue(new TypeError("undefined is not an object"));
    const store = new LibraryStore({ client });
    await store.reload();
    expect(store.getState().error?.message).toBe("Something went wrong. Try again.");
    log.mockRestore();
  });

  it("loads the first page with counts, then the next page by cursor", async () => {
    const { store, queries } = setup((q) =>
      q.get("cursor") === "c2" ? { items: [item("c")], as_of: 1 } : { items: [item("a"), item("b")], next: "c2", counts, as_of: 1 },
    );
    await store.reload();
    expect(store.getState().items.map((i) => i.id)).toEqual(["a", "b"]);
    expect(store.getState().counts?.total).toBe(3);
    expect(store.getState().ready).toBe(true);
    await store.loadMore();
    expect(store.getState().items.map((i) => i.id)).toEqual(["a", "b", "c"]);
    expect(store.getState().next).toBeUndefined();
    await store.loadMore();
    expect(queries()).toEqual(["limit=2&sessions=true", "cursor=c2&limit=2&sessions=true"]);
  });

  it("tells that a search may miss text while the server still reads older artifacts", async () => {
    let reading = true;
    const { store } = setup((q) => ({ items: [item("a")], counts, as_of: 1, ...(reading && q.get("q") ? { still_reading: true } : {}) }));
    const says = () => stillReading(store.getState().filters.q, [store.getState().view]);
    await store.reload();
    expect(says()).toBe(false);
    store.setFilters((f) => ({ ...f, q: "refund" }));
    await vi.runAllTimersAsync();
    expect(says()).toBe(true);
    reading = false;
    await store.reload();
    expect(says()).toBe(false);
  });

  it("fetches at once for chips and after a pause for typing", async () => {
    const { store, queries } = setup(() => ({ items: [], counts, as_of: 1 }));
    store.setFilters((f) => ({ ...f, need: true }));
    await vi.runAllTimersAsync();
    expect(queries()).toEqual(["limit=2&need=true"]);
    store.setFilters((f) => ({ ...f, q: "c" }));
    store.setFilters((f) => ({ ...f, q: "ch" }));
    expect(queries()).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(20);
    expect(queries()).toEqual(["limit=2&need=true", "limit=2&need=true&q=ch"]);
  });

  it("without an answer to a new search, no row says it was found and the count is known to be of the search before", async () => {
    let down = false;
    const { store } = setup(() =>
      down
        ? { status: 503, body: { error: { kind: "internal", message: "down" } } }
        : { items: [{ ...item("a"), found: { in: "text", post: "p_1" } }], counts, as_of: 1 },
    );
    store.setFilters((f) => ({ ...f, q: "tapir" }));
    await vi.runAllTimersAsync();
    expect(store.getState().items[0]?.found).toBeTruthy();
    expect(store.getState().answered.q).toBe("tapir");
    // Another filter on the same search: what the rows say still holds.
    store.setFilters((f) => ({ ...f, need: true }));
    expect(store.getState().items[0]?.found).toBeTruthy();
    down = true;
    store.setFilters((f) => ({ ...f, q: "lemur" }));
    expect(store.getState().items.map((i) => [i.id, i.found])).toEqual([["a", undefined]]);
    await vi.runAllTimersAsync();
    expect(store.getState().error).toBeTruthy();
    expect(store.getState().items.map((i) => [i.id, i.found])).toEqual([["a", undefined]]);
    expect(store.getState().answered.q).toBe("tapir");
  });

  it("keeps search pending when the prior page arrives during typing", async () => {
    const { store } = setup(() => ({ items: [], counts, as_of: 1 }));
    const first = store.reload();
    store.setFilters((f) => ({ ...f, q: "new" }));
    await first;
    expect(store.getState().loading).toBe(true);
    await vi.runAllTimersAsync();
    expect(store.getState().loading).toBe(false);
  });

  it("drops an older answer that arrives after a newer request", async () => {
    let n = 0;
    const { store } = setup(() => ({ items: [item(`r${++n}`)], counts, as_of: 1 }));
    const first = store.reload();
    const second = store.reload();
    await Promise.all([first, second]);
    expect(store.getState().items.map((i) => i.id)).toEqual(["r2"]);
  });

  it("refreshes once after a burst of changes, keeping as many rows as are loaded", async () => {
    const { store, queries } = setup(() => ({ items: [item("a"), item("b"), item("c")], counts, as_of: 1 }));
    await store.reload();
    store.changed();
    store.changed();
    await vi.advanceTimersByTimeAsync(20);
    expect(queries()).toEqual(["limit=2&sessions=true", "limit=3&sessions=true"]);
  });

  it("keeps the error and stays ready when the server fails", async () => {
    const { store } = setup(() => ({ status: 500, body: { error: { kind: "internal", message: "down" } } }));
    await store.reload();
    expect(store.getState().error?.message).toBe("down");
    expect(store.getState().ready).toBe(true);
  });

  it("keeps a star given while the list was being fetched: the answer from before it is dropped", async () => {
    let starred = false;
    const { store, queries } = setup(() => ({ items: [{ ...item("a"), starred }], counts, as_of: 1 }));
    await store.reload();
    const before = store.reload();
    const star = store.setStar("a", true);
    starred = true;
    await before;
    expect(store.getState().items[0]!.starred).toBe(true);
    await star;
    await vi.runAllTimersAsync();
    expect(store.getState().items[0]!.starred).toBe(true);
    expect(store.getState().loading).toBe(false);
    expect(queries()).toHaveLength(3);
  });

  it("stars at once and puts it back when the server refuses", async () => {
    const { store, f } = setup(() => ({ items: [item("a")], counts, as_of: 1 }));
    await store.reload();
    const seen: boolean[] = [];
    store.subscribe((s) => seen.push(!!s.items[0]?.starred));
    await store.setStar("a", true);
    expect(store.getState().items[0]!.starred).toBe(true);
    expect(store.getState().counts!.starred).toBe(1);
    await expect(store.setStar("a", false)).rejects.toThrow("boom");
    expect(store.getState().items[0]!.starred).toBe(true);
    expect(seen).toEqual([true, false, true]);
    expect(f.calls.filter((c) => c.url.includes("/star")).map((c) => c.method)).toEqual(["POST", "DELETE"]);
  });

  it("changes Group by without fetching", () => {
    const { store, queries } = setup(() => ({ items: [], as_of: 1 }));
    store.setGroupBy("author");
    expect(store.getState().groupBy).toBe("author");
    expect(store.getState().filters).toEqual(NO_FILTERS);
    expect(queries()).toEqual([]);
  });

  it("stop clears the account's rows, counts, search and ready flag", async () => {
    const { store, queries } = setup(() => ({ items: [item("a")], counts, as_of: 1 }));
    await store.reload();
    store.setFilters((f) => ({ ...f, q: "secret" }));
    await vi.runAllTimersAsync();
    expect(store.getState().ready).toBe(true);
    store.stop();
    expect(store.getState()).toMatchObject({
      filters: NO_FILTERS,
      items: [],
      counts: undefined,
      next: undefined,
      ready: false,
      loading: false,
      loadingMore: false,
    });
    expect(store.getState().error).toBeUndefined();
    const before = queries().length;
    await store.reload();
    expect(queries()).toHaveLength(before + 1);
  });
  it("clears an opened artifact's new mark at once", async () => {
    const { store } = setup(() => ({
      items: [
        { ...item("a"), unread: true },
        { ...item("b"), unread: true },
      ],
      as_of: 1,
    }));
    await store.reload();
    const before = store.getState();
    store.markSeen("a");
    expect(store.getState().items.map((i) => !!i.unread)).toEqual([false, true]);
    store.markSeen("a");
    store.markSeen("nope");
    expect(store.getState()).not.toBe(before);
  });

  it("read on another device, a row keeps its place and loses the mark and the number, without a request", async () => {
    let bAt = 20;
    const { store, queries } = setup(() => ({
      items: [item("a", { updated_at: 30 }), item("b", { updated_at: bAt, unread: true })],
      as_of: 1,
    }));
    store.setGroupBy("date");
    await store.reload();
    bAt = 40; // a new version, shown where the row stands
    await store.reload();
    expect(toShow(store.getState().view, "date").map((i) => i.id)).toEqual(["b"]);
    const asked = queries().length;
    store.markSeen("b", 39);
    expect(store.getState().items.map((i) => !!i.unread)).toEqual([false, true]);
    expect(toShow(store.getState().view, "date")).toHaveLength(1);
    store.markSeen("b", 40);
    expect(store.getState().items.map((i) => [i.id, !!i.unread])).toEqual([
      ["a", false],
      ["b", false],
    ]);
    expect(toShow(store.getState().view, "date")).toEqual([]);
    await vi.advanceTimersByTimeAsync(1000);
    expect(queries()).toHaveLength(asked);
  });

  it("read on another device while an answer is on its way: only what changed since is still new", async () => {
    let at = 20;
    const { store } = setup(() => ({ items: [item("a", { updated_at: at, unread: true })], as_of: 1 }));
    const first = store.reload();
    store.markSeen("a", 20);
    await first;
    expect(store.getState().items[0]?.unread).toBe(false);
    at = 21;
    const second = store.reload();
    store.markSeen("a", 20);
    await second;
    expect(store.getState().items[0]?.unread).toBe(true);
  });

  it("keeps what you opened read when an answer from before says otherwise", async () => {
    const { store } = setup(() => ({ items: [item("a", { unread: true }), item("b", { unread: true })], counts, as_of: 1 }));
    const asked = store.reload();
    store.markSeen("a");
    await asked;
    expect(store.getState().items.map((i) => !!i.unread)).toEqual([false, true]);
    await store.reload();
    expect(store.getState().items.map((i) => !!i.unread)).toEqual([true, true]);
  });

  it("has every starred row at once, those past the first page too, and stars or opens them there", async () => {
    const { store, queries } = setup((q) =>
      q.get("star")
        ? { items: [item("b", { starred: true }), item("a", { starred: true, unread: true })], as_of: 1 }
        : { items: [item("b", { starred: true }), item("c")], next: "c2", counts: { ...counts, starred: 2 }, as_of: 1 },
    );
    await store.reload();
    expect(queries()).toEqual(["limit=2&sessions=true", "limit=200&star=true"]);
    const top = () => {
      const s = store.getState();
      return buildSections(s.items, "client", { counts: s.counts, beyond: s.starred })[0]?.blocks[0]?.items.map((i) => i.id);
    };
    expect(top()).toEqual(["b", "a"]);
    store.markSeen("a");
    expect(store.getState().starred.some((i) => i.unread)).toBe(false);
    await store.setStar("a", false).catch(() => undefined);
    // The server refused: it is starred again.
    expect(top()).toEqual(["b", "a"]);
    store.stop();
    expect(store.getState().starred).toEqual([]);
  });

  it("asks for no starred rows when the page has them all, in a search or under the starred filter", async () => {
    const { store, queries } = setup((q) => ({
      items: [item("a", { starred: true })],
      next: "c2",
      counts: { ...counts, starred: q.get("star") || q.get("q") ? 9 : 1 },
      as_of: 1,
    }));
    await store.reload();
    store.setFilters((f) => ({ ...f, star: true }));
    await vi.runAllTimersAsync();
    store.setFilters({ ...NO_FILTERS, q: "x" });
    await vi.runAllTimersAsync();
    expect(queries()).toHaveLength(3);
  });
});
