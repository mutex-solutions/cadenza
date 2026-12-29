import { describe, expect, it } from "vitest";
import type { LibraryItem, LibraryPage, Machine } from "@cadenza/app-transport/api";
import { ApiError, PlainError, type Client } from "@cadenza/app-transport";
import type { Source } from "../sources/sources.ts";
import { heardFeatures } from "../serverFeatures.ts";
import { libItem } from "../test/library.ts";
import { EMPTY_FILTER } from "./sourceFilter.ts";
import { libraryRows } from "./rows.ts";
import type { SourceConnection } from "./sourceLibrary.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";

const NOW = 100 * 60_000;

interface Fake {
  client: Client;
  calls: { name: string; opts: unknown }[];
  pages: LibraryPage[];
  machines: Machine[];
  fail?: ApiError | Error;
}

/** A client that answers library pages in order, the machines list, and star/unstar. */
function fakeClient(pages: LibraryPage[], machines: Machine[] = []): Fake {
  const f: Fake = { calls: [], pages, machines, client: undefined as unknown as Client };
  const call = async (name: string, opts?: unknown) => {
    f.calls.push({ name, opts });
    if (f.fail) throw f.fail;
    if (name === "library") return f.pages.shift() ?? { items: [], as_of: 0 };
    if (name === "machines") return { machines: f.machines };
    return undefined;
  };
  f.client = { baseUrl: "", call, url: () => "", authHeaders: () => ({}) } as unknown as Client;
  heardFeatures(f.client);
  return f;
}

const page = (items: LibraryItem[], next?: string): LibraryPage => ({ items, as_of: 1, ...(next ? { next } : {}) });
const src = (id: string, url = `https://${id}`): Source => ({ id, name: id, url, addedAt: 0 });
function store(conns: SourceConnection[]) {
  for (const { client } of conns) if (client) heardFeatures(client);
  return new SourcesLibraryStore({ connections: conns, now: () => NOW, pageSize: 2 });
}

describe("SourcesLibraryStore", () => {
  it("shows the mode when a source first reports it", async () => {
    const s = store([{ source: src("home"), client: fakeClient([]).client }]);
    await s.refresh();
    s.setMode("home", "Local");
    expect(s.getState().libs[0]?.source.mode).toBe("Local");
  });

  it("loads every source's first page with the filter, and its machines", async () => {
    const home = fakeClient(
      [page([libItem("a1")])],
      [
        { id: "m1", name: "vm0", created_at: 0, last_seen_at: NOW - 60_000, sessions: 1 },
        { id: "m2", name: "old", created_at: 0, last_seen_at: NOW - 3 * 3600_000, sessions: 0 },
      ],
    );
    const s = store([
      { source: src("home"), client: home.client },
      { source: src("cadenza.mutex.solutions"), client: null },
    ]);
    let changes = 0;
    s.subscribe(() => changes++);
    await s.setFilter({ ...EMPTY_FILTER, q: " x ", need: true });
    const st = s.getState();
    expect(st.loading).toBe(false);
    expect(changes).toBeGreaterThan(1);
    expect(home.calls[0]).toEqual({ name: "library", opts: { query: { q: "x", need: true, limit: 2 } } });
    expect(st.libs.map((l) => [l.source.id, l.source.mode, l.signedIn])).toEqual([
      ["home", undefined, true],
      ["cadenza.mutex.solutions", "Hosted", false],
    ]);
    expect(st.libs[0]?.machines).toEqual([
      { id: "m1", name: "vm0", online: true },
      { id: "m2", name: "old", online: false, seenAgo: "3 h" },
    ]);
    expect(s.getState()).toBe(st);
  });

  it("is loading from the start when it has sources, until a load or a pull to refresh ends", async () => {
    expect(store([]).getState().loading).toBe(false);
    const s = store([{ source: src("home"), client: null }]);
    expect(s.getState().loading).toBe(true);
    await s.refresh();
    expect(s.getState()).toMatchObject({ loading: false, refreshing: false });
  });

  it("leaves out sources the Where filter excludes", async () => {
    const a = fakeClient([page([libItem("a1")])]);
    const b = fakeClient([page([libItem("b1")])]);
    const s = store([
      { source: src("a"), client: a.client },
      { source: src("b"), client: b.client },
    ]);
    await s.setFilter({ ...EMPTY_FILTER, where: { source: "b", machine: "m1" } });
    expect(a.calls).toEqual([]);
    expect(s.getState().libs.map((l) => l.source.id)).toEqual(["b"]);
    expect(b.calls[0]?.opts).toEqual({ query: { machine: "m1", limit: 2 } });
    // Where's choices still list both sources once a's library is in.
    await s.setFilter(EMPTY_FILTER);
    await s.setFilter({ ...EMPTY_FILTER, where: { source: "b" } });
    expect(s.getState().libs.map((l) => l.source.id)).toEqual(["b"]);
    expect(s.getState().allLibs.map((l) => l.source.id)).toEqual(["a", "b"]);
  });

  it("pages on with the cursor", async () => {
    const a = fakeClient([page([libItem("a1"), libItem("a2")], "c1"), page([libItem("a3")])]);
    const s = store([{ source: src("a"), client: a.client }]);
    await s.refresh();
    await s.loadMore("a");
    await s.loadMore("a"); // no next page: no call
    expect(s.getState().libs[0]?.items.map((i) => i.id)).toEqual(["a1", "a2", "a3"]);
    expect(a.calls.filter((c) => c.name === "library").map((c) => c.opts)).toEqual([
      { query: { sessions: true, limit: 2 } },
      { query: { sessions: true, limit: 2, cursor: "c1" } },
    ]);
  });

  it.each<[string, Error, { signedIn: boolean; reachable: boolean; items: number; error: string | null }]>([
    ["offline keeps what it had", new ApiError("offline", "Can't reach", 0), { signedIn: true, reachable: false, items: 1, error: null }],
    [
      "unauthorized signs the source out",
      new ApiError("unauthorized", "Log in", 401),
      { signedIn: false, reachable: true, items: 0, error: null },
    ],
    ["other errors are reported", new ApiError("http", "Boom", 500), { signedIn: true, reachable: true, items: 1, error: "Boom." }],
    [
      "a failure of the system is worded",
      new TypeError("undefined is not an object"),
      { signedIn: true, reachable: true, items: 1, error: "Something went wrong. Try again." },
    ],
  ])("%s", async (_name, fail, want) => {
    const a = fakeClient([page([libItem("a1")])]);
    const s = store([{ source: src("a"), client: a.client }]);
    await s.refresh();
    a.fail = fail;
    await s.refresh();
    const lib = s.getState().libs[0];
    expect({ signedIn: lib?.signedIn, reachable: lib?.reachable, items: lib?.items.length, error: s.getState().error }).toEqual(want);
    expect(lib?.staleFor).toBe(want.reachable ? undefined : "now");
  });

  it("without an answer to a new search, no row says it was found", async () => {
    const found = { in: "text", post: "p_1" };
    const a = fakeClient([{ ...page([{ ...libItem("a1"), found }]) }]);
    const s = store([{ source: src("a"), client: a.client }]);
    await s.setFilter({ ...EMPTY_FILTER, q: "tapir" });
    const shown = () => s.getState().libs[0]?.items.map((i) => [i.id, i.found]);
    expect(shown()).toEqual([["a1", found]]);
    a.fail = new ApiError("http", "Boom", 500);
    const answer = s.setFilter({ ...EMPTY_FILTER, q: "lemur" });
    expect(shown()).toEqual([["a1", undefined]]);
    await answer;
    expect(shown()).toEqual([["a1", undefined]]);
  });

  it("reloads one source quietly", async () => {
    const a = fakeClient([page([libItem("a1")]), page([libItem("a2")])]);
    const b = fakeClient([page([libItem("b1")])]);
    const s = store([
      { source: src("a"), client: a.client },
      { source: src("b"), client: b.client },
    ]);
    await s.refresh();
    const flags: boolean[] = [];
    s.subscribe(() => flags.push(s.getState().refreshing || s.getState().loading));
    await s.reload("a");
    expect(flags.every((f) => !f)).toBe(true);
    expect(s.getState().libs.map((l) => l.items[0]?.id)).toEqual(["a2", "b1"]);
    expect(b.calls.filter((c) => c.name === "library")).toHaveLength(1);
  });

  it("keeps the loaded row count across change-event reloads and pull to refresh, but resets it for a new filter", async () => {
    const a = fakeClient([
      page([libItem("a1"), libItem("a2")], "c1"),
      page([libItem("a3")]),
      page([libItem("a1"), libItem("a2"), libItem("a3")]),
      page([libItem("a1"), libItem("a2"), libItem("a3")]),
      page([libItem("a1")]),
    ]);
    const s = store([{ source: src("a"), client: a.client }]);
    await s.setFilter({ ...EMPTY_FILTER, q: "x" });
    await s.loadMore("a");
    expect(s.getState().libs[0]?.items).toHaveLength(3);

    await s.reload("a");
    expect(s.getState().libs[0]?.items).toHaveLength(3);
    await s.refresh();
    expect(s.getState().libs[0]?.items).toHaveLength(3);
    expect(a.calls.filter((c) => c.name === "library").map((c) => c.opts)).toEqual([
      { query: { q: "x", limit: 2 } },
      { query: { q: "x", limit: 2, cursor: "c1" } },
      { query: { q: "x", limit: 3 } },
      { query: { q: "x", limit: 3 } },
    ]);

    await s.setFilter({ ...EMPTY_FILTER, q: "y" });
    expect(a.calls.filter((c) => c.name === "library").at(-1)?.opts).toEqual({ query: { q: "y", limit: 2 } });
  });

  it("restores 250 loaded rows with bounded cursor pages on reload", async () => {
    const all = Array.from({ length: 250 }, (_, i) => libItem(`a${i}`, { updated_at: 10_000 - i }));
    const pages = [0, 50, 100, 150, 200].map((at) => page(all.slice(at, at + 50), `p${at}`));
    // reload: first 200, then the remaining 50
    pages.push(page(all.slice(0, 200), "r200"), page(all.slice(200)));
    const a = fakeClient(pages);
    const s = new SourcesLibraryStore({ connections: [{ source: src("a"), client: a.client }], now: () => NOW, pageSize: 50 });
    await s.refresh();
    for (let i = 0; i < 4; i++) await s.loadMore("a");
    expect(s.getState().libs[0]?.items).toHaveLength(250);

    await s.reload("a");
    expect(s.getState().libs[0]?.items).toHaveLength(250);
    const reloadCalls = a.calls.filter((c) => c.name === "library").slice(5);
    expect(reloadCalls.map((c) => c.opts)).toEqual([
      { query: { sessions: true, limit: 200 } },
      { query: { sessions: true, limit: 50, cursor: "r200" } },
    ]);
  });

  it.each([
    ["reload first", "more first"],
    ["reload first", "reload first"],
    ["more first", "more first"],
    ["more first", "reload first"],
  ] as const)("coordinates a quiet reload and loadMore started %s, finishing %s", async (start, finish) => {
    const gates: Record<"reload" | "more", () => void> = {
      reload: () => undefined,
      more: () => undefined,
    };
    const waits: Record<"reload" | "more", Promise<void>> = {
      reload: new Promise((r) => (gates.reload = r)),
      more: new Promise((r) => (gates.more = r)),
    };
    let first = true;
    const client = {
      baseUrl: "",
      authHeaders: () => ({}),
      url: () => "",
      call: async (name: string, opts?: unknown) => {
        if (name === "machines") return { machines: [] };
        if (first) {
          first = false;
          return page([libItem("a1"), libItem("a2")], "c1");
        }
        const q = (opts as { query: { cursor?: string } }).query;
        if (q.cursor) {
          await waits.more;
          return page([libItem("a3"), libItem("a4")]);
        }
        await waits.reload;
        return page([libItem("a1"), libItem("a2")], "c1");
      },
    } as unknown as Client;
    const s = store([{ source: src("a"), client }]);
    await s.refresh();
    let reload: Promise<void>;
    let more: Promise<void>;
    if (start === "reload first") {
      reload = s.reload("a");
      more = s.loadMore("a");
    } else {
      more = s.loadMore("a");
      reload = s.reload("a");
    }
    if (finish === "more first") {
      gates.more();
      await more;
      gates.reload();
    } else {
      gates.reload();
      await reload;
      gates.more();
    }
    await Promise.all([reload, more]);
    expect(s.getState().libs[0]?.items.map((i) => i.id)).toEqual(["a1", "a2", "a3", "a4"]);
  });

  it("shows a later unstar from another device after the star was confirmed", async () => {
    const a = fakeClient([page([libItem("a1")]), page([libItem("a1", { starred: false })])]);
    const s = store([{ source: src("a"), client: a.client }]);
    await s.refresh();
    await s.star("a", "a1", true);
    await s.refresh();
    expect(s.getState().libs[0]?.items[0]?.starred).toBe(false);
  });

  it("stars at once and puts it back when the server refuses", async () => {
    const a = fakeClient([page([libItem("a1")])]);
    const s = store([{ source: src("a"), client: a.client }]);
    await s.refresh();
    expect(await s.star("a", "a1", true)).toBe("taken");
    expect(s.getState().libs[0]?.items[0]?.starred).toBe(true);
    expect(a.calls.at(-1)).toEqual({ name: "star", opts: { params: { id: "a1" } } });
    a.fail = new ApiError("http", "No", 500);
    expect(await s.star("a", "a1", false)).toEqual({ failed: a.fail });
    expect(s.getState().libs[0]?.items[0]?.starred).toBe(true);
    expect(s.getState().error).toBe("No.");
  });

  it("ignores a slower, older load", async () => {
    let release: (() => void) | undefined;
    const slow = new Promise<void>((r) => (release = r));
    const a = fakeClient([]);
    let n = 0;
    const base = a.client.call;
    a.client = {
      ...a.client,
      call: (async (name: string, opts?: unknown) => {
        if (name === "library" && n++ === 0) {
          await slow;
          return page([libItem("old")]);
        }
        return name === "library" ? page([libItem("new")]) : (base as (n: string, o?: unknown) => Promise<unknown>)(name, opts);
      }) as Client["call"],
    };
    const s = store([{ source: src("a"), client: a.client }]);
    const first = s.setFilter({ ...EMPTY_FILTER, q: "o" });
    await s.setFilter({ ...EMPTY_FILTER, q: "n" });
    release?.();
    await first;
    expect(s.getState().libs[0]?.items.map((i) => i.id)).toEqual(["new"]);
  });
  describe("while a newer load has replaced an older one", () => {
    /** One source whose library answers wait until the test gives them, in any order. */
    function slow() {
      const waiting: { answer: (p: LibraryPage) => void; fail: (e: Error) => void }[] = [];
      const call = (name: string) =>
        name === "library"
          ? new Promise<LibraryPage>((answer, fail) => void waiting.push({ answer, fail }))
          : Promise.resolve({ machines: [] });
      const s = store([{ source: src("a"), client: { call } as unknown as Client }]);
      return { s, waiting, shown: () => ({ loading: s.getState().loading, items: s.getState().libs[0]?.items.map((i) => i.id) }) };
    }

    it("stays loading after Clear when the pull to refresh before it ends", async () => {
      const { s, waiting, shown } = slow();
      const filtered = s.setFilter({ ...EMPTY_FILTER, q: "zzz" });
      waiting[0]?.answer(page([]));
      await filtered;
      const pulled = s.refresh();
      const cleared = s.setFilter(EMPTY_FILTER);
      waiting[1]?.answer(page([]));
      await pulled;
      expect(shown()).toEqual({ loading: true, items: [] });
      waiting[2]?.answer(page([libItem("a1")]));
      await cleared;
      expect(shown()).toEqual({ loading: false, items: ["a1"] });
    });

    it("stays loading when the app comes to the front during its first load", async () => {
      const { s, waiting, shown } = slow();
      const first = s.setFilter(EMPTY_FILTER);
      const again = s.reload();
      waiting[0]?.answer(page([libItem("a1")]));
      await first;
      expect(shown()).toEqual({ loading: true, items: undefined });
      waiting[1]?.answer(page([libItem("a1")]));
      await again;
      expect(shown()).toEqual({ loading: false, items: ["a1"] });
    });

    it.each([
      ["offline", new ApiError("offline", "Can't reach it.", 0)],
      ["signed out", new ApiError("unauthorized", "Sign in.", 401)],
      ["an error", new PlainError("boom")],
    ])("ends loading when the newest load fails: %s", async (_name, error) => {
      const { s, waiting, shown } = slow();
      const first = s.setFilter(EMPTY_FILTER);
      const again = s.reload();
      waiting[1]?.fail(error);
      await again;
      expect(shown().loading).toBe(false);
      waiting[0]?.answer(page([]));
      await first;
      expect(shown().loading).toBe(false);
    });

    it("ends loading when what is kept on the phone can't even be asked for", async () => {
      const kept = {
        load: () => {
          throw new Error("no disk");
        },
        save: async () => undefined,
      };
      const s = new SourcesLibraryStore({ connections: [{ source: src("a"), client: fakeClient([]).client }], kept });
      await expect(s.setFilter(EMPTY_FILTER)).rejects.toThrow("no disk");
      expect(s.getState().loading).toBe(false);
    });
  });

  it("clears an opened artifact's new mark on its source only", async () => {
    const a = fakeClient([page([libItem("x", { unread: true })])]);
    const b = fakeClient([page([libItem("x", { unread: true })])]);
    const s = store([
      { source: src("a"), client: a.client },
      { source: src("b"), client: b.client },
    ]);
    await s.setFilter(EMPTY_FILTER);
    let changes = 0;
    s.subscribe(() => changes++);
    s.markSeen("a", "x");
    s.markSeen("a", "x");
    expect(changes).toBe(1);
    expect(s.getState().libs.map((l) => l.items[0]?.unread)).toEqual([false, true]);
  });

  it("has every starred row at once, those past the first page too", async () => {
    const counts = { total: 9, matching: 9, needs_you: 0, starred: 2, clients: [], agents: [], authors: [] };
    const a = fakeClient([
      { ...page([libItem("a1", { starred: true }), libItem("a2")], "c1"), counts },
      page([libItem("a1", { starred: true }), libItem("a9", { starred: true, unread: true })]),
    ]);
    const s = store([{ source: src("a"), client: a.client }]);
    await s.refresh();
    const top = () =>
      libraryRows(s.getState().libs, "client", { now: NOW }).flatMap((r) =>
        r.kind === "item" && r.key.startsWith("star/") ? [r.item.id] : [],
      );
    expect(top()).toEqual(["a1", "a9"]);
    s.markSeen("a", "a9");
    expect(s.getState().libs[0]?.starred?.some((i) => i.unread)).toBe(false);
    await s.star("a", "a9", false);
    expect(top()).toEqual(["a1"]);
  });

  it("tells which source still reads older artifacts for a search, and forgets it out of reach", async () => {
    const home = fakeClient([{ ...page([libItem("a1")]), still_reading: true }]);
    const s = store([{ source: src("home"), client: home.client }]);
    await s.setFilter({ ...EMPTY_FILTER, q: "refund" });
    expect(s.getState().libs[0]?.view?.stillReading).toBe(true);
    home.fail = new ApiError("network", "down", 0);
    await s.reload();
    expect(s.getState().libs[0]?.view?.stillReading).toBeUndefined();
  });
});
