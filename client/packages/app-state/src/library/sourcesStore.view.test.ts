// The phone's store: the same held order as the web's, for every source at once.
import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { fakeLibrary, libItem, yourItem } from "../test/library.ts";
import type { GroupBy } from "./filters.ts";
import { libraryRows, type LibraryRowOptions } from "./rows.ts";
import { EMPTY_FILTER, isFiltering } from "./sourceFilter.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";

const DAY = 24 * 3600_000;
const NOW = 100 * DAY;

const run = (n: number, prefix: string, extra: Partial<LibraryItem> = {}) =>
  Array.from({ length: n }, (_, i) => libItem(`${prefix}${i + 1}`, { updated_at: NOW - 1_000 - i, ...extra }));

function setup(sources: Record<string, LibraryItem[]>, pageSize = 50) {
  const servers = Object.fromEntries(Object.entries(sources).map(([id, rows]) => [id, fakeLibrary(rows)]));
  const connections = Object.entries(servers).map(([id, s]) => ({
    source: { id, name: id, url: `https://${id}`, addedAt: 0 },
    client: s.client,
  }));
  const store = new SourcesLibraryStore({ connections, now: () => NOW, pageSize });
  const rows = (by: GroupBy = "client", over: Partial<LibraryRowOptions> = {}) =>
    libraryRows(store.getState().libs, by, { now: NOW, limited: !isFiltering(store.getState().filter), ...over });
  /** The rows as short words: ids, and what stands between them. */
  const shown = (by?: GroupBy, over?: Partial<LibraryRowOptions>) =>
    rows(by, over).flatMap((r) => {
      if (r.kind === "item") return r.done ? `${r.item.id} done` : r.item.id;
      if (r.kind === "more") return `+${r.more} ${r.what}${r.fewer ? " fewer" : ""}`;
      if (r.kind === "older") return `older ${r.count}${r.open ? " open" : ""}`;
      if (r.kind === "session") return `> ${r.box}`;
      return [];
    });
  return { servers, store, rows, shown };
}

describe("the phone's library", () => {
  it("shows five rows of a session, then more in place, fetched when they aren't here", async () => {
    const t = setup({ home: [...run(12, "a"), yourItem("y1", { updated_at: 5 })] }, 6);
    await t.store.refresh();
    expect(t.shown()).toEqual(["> s:s1", "a1", "a2", "a3", "a4", "a5", "+5 rows"]);
    await t.store.showMore("home", "s:s1");
    expect(t.servers.home!.asked.at(-1)).toMatchObject({ session: "s1" });
    expect(t.shown().slice(-2)).toEqual(["a10", "+2 rows fewer"]);
    t.store.showFewer("home", "s:s1");
    expect(t.shown().slice(-2)).toEqual(["a5", "+5 rows"]);
    t.store.showFewer("home", "s:s1", "a7");
    expect(t.shown()).toContain("a7");
  });

  it("leaves a row that came meanwhile behind the button when it shows five more", async () => {
    const t = setup({ home: run(12, "a") }, 6);
    await t.store.refresh();
    t.servers.home!.put("new", { updated_at: NOW });
    await t.store.showMore("home", "s:s1");
    expect(t.shown()).not.toContain("new");
    expect(t.store.getState().libs[0]?.view?.waiting.map((i) => i.id)).toEqual(["new"]);
  });

  it("forgets a failed Show 5 more once it works", async () => {
    const t = setup({ home: run(12, "a") }, 6);
    await t.store.refresh();
    t.servers.home!.fail = new ApiError("internal", "Broken", 500);
    await t.store.showMore("home", "s:s1");
    expect(t.store.getState().error).toBe("Broken.");
    t.servers.home!.fail = undefined;
    await t.store.showMore("home", "s:s1");
    expect(t.store.getState().error).toBeNull();
  });

  it("puts old sessions under one line that opens in place", async () => {
    const old = Array.from({ length: 6 }, (_, i) => libItem(`o${i + 1}`, { session_id: `t${i + 1}`, updated_at: NOW - 4 * DAY - i }));
    const t = setup({ home: [...run(1, "a"), ...old] });
    await t.store.refresh();
    expect(t.shown()).toEqual(["> s:s1", "a1", "older 6"]);
    t.store.toggleBox("home", "old:m:m1");
    t.store.toggleBox("home", "s:t2");
    expect(t.shown().slice(2)).toEqual(["older 6 open", "> s:t1", "> s:t2", "o2", "> s:t3", "> s:t4", "> s:t5", "+1 sessions"]);
    await t.store.showMore("home", "old:m:m1");
    expect(t.shown().at(-1)).toBe("+0 sessions fewer");
    t.store.sort();
    t.store.reveal("home", "o6");
    expect(t.shown()).toContain("o6");
    const keys = t.rows().map((r) => r.key);
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("folds a group by hand, says what waits in it, and ignores that while filtering", async () => {
    const t = setup({ home: run(2, "a", { unread: true, needs_you: true }) });
    await t.store.refresh();
    const folded = (key: string) => key === "home/m:m1";
    expect(t.shown("client", { folded })).toEqual([]);
    expect(t.rows("client", { folded }).at(-1)).toMatchObject({ folded: true, waits: { total: 2, unread: 2, needsYou: 2 } });
    await t.store.setFilter({ ...EMPTY_FILTER, need: true });
    expect(t.shown("client", { folded })).toEqual(["> s:s1", "a1", "a2"]);
  });

  it("holds the order over a reload; the button shows what is new in every source", async () => {
    const t = setup({ home: run(2, "a"), work: run(2, "b") });
    await t.store.refresh();
    t.servers.home!.put("n1", { updated_at: NOW });
    t.servers.work!.put("n2", { updated_at: NOW + 1 });
    t.servers.home!.put("a2", { updated_at: NOW });
    await t.store.reload();
    expect(t.shown()).toEqual(["> s:s1", "a1", "a2", "> s:s1", "b1", "b2"]);
    expect(t.store.getState().libs.map((l) => l.view?.waiting.length)).toEqual([1, 1]);
    expect(t.store.showNew()).toEqual({ source: "work", id: "n2" });
    expect(t.shown()).toEqual(["> s:s1", "n1", "a2", "a1", "> s:s1", "n2", "b1", "b2"]);
  });

  it("makes the order new on pull to refresh and a change of grouping", async () => {
    const t = setup({ home: run(2, "a") });
    await t.store.refresh();
    t.servers.home!.put("a2", { updated_at: NOW });
    await t.store.reload();
    expect(t.shown("none")).toEqual(["a1", "a2"]);
    t.store.setGroupBy("none");
    expect(t.shown("none")).toEqual(["a2", "a1"]);
    t.servers.home!.put("a1", { updated_at: NOW + 1 });
    await t.store.refresh();
    expect(t.shown("none")).toEqual(["a1", "a2"]);
  });

  it("makes the order new also when the app comes to the front during a pull to refresh", async () => {
    const t = setup({ home: run(2, "a") });
    await t.store.refresh();
    t.servers.home!.put("a2", { updated_at: NOW });
    await Promise.all([t.store.refresh(), t.store.reload()]);
    expect(t.shown()).toEqual(["> s:s1", "a2", "a1"]);
  });

  it("asks for the counts of sessions only where it shows sessions", async () => {
    const t = setup({ home: run(1, "a") });
    const last = () => t.servers.home!.asked.at(-1)?.sessions;
    await t.store.refresh();
    expect(last()).toBe(true);
    await t.store.setFilter({ ...EMPTY_FILTER, q: "Artifact" });
    expect(last()).toBeUndefined();
    t.store.setGroupBy("author");
    await t.store.setFilter(EMPTY_FILTER);
    expect(last()).toBeUndefined();
  });

  it("keeps answered rows as Done under Needs you, but not what you archive", async () => {
    const t = setup({ home: run(3, "a", { needs_you: true }) });
    await t.store.setFilter({ ...EMPTY_FILTER, need: true });
    t.servers.home!.put("a1", { needs_you: false });
    t.servers.home!.drop("a3");
    t.store.removed("home", "a3");
    await t.store.reload();
    expect(t.shown()).toEqual(["> s:s1", "a1 done", "a2"]);
    t.servers.home!.put("a3", { updated_at: NOW, needs_you: true });
    t.store.returned("home", "a3");
    await t.store.reload("home");
    expect(t.shown()).toContain("a3");
  });

  it("holds the order after a pull that failed", async () => {
    const t = setup({ home: run(3, "a") });
    await t.store.refresh();
    t.servers.home!.fail = new ApiError("offline", "Can't reach", 0);
    await t.store.refresh();
    t.servers.home!.fail = undefined;
    t.servers.home!.put("a3", { updated_at: NOW });
    await t.store.reload();
    expect(t.shown("none")).toEqual(["a1", "a2", "a3"]);
    await t.store.refresh();
    expect(t.shown("none")).toEqual(["a3", "a1", "a2"]);
  });

  it("keeps Show 5 more to try again after a fetch failed offline, and comes back with it", async () => {
    const t = setup({ home: run(12, "a") }, 5);
    await t.store.refresh();
    t.servers.home!.fail = new ApiError("offline", "Can't reach", 0);
    await t.store.showMore("home", "s:s1");
    expect(t.shown()).toEqual(["> s:s1", "a1", "a2", "a3", "a4", "a5", "+5 rows"]);
    expect(t.store.getState().libs[0]?.reachable).toBe(false);
    await t.store.showMore("home", "s:s1");
    expect(t.shown().at(-1)).toBe("+5 rows");
    t.servers.home!.fail = undefined;
    await t.store.showMore("home", "s:s1");
    await vi.waitFor(() => expect(t.store.getState().libs[0]?.reachable).toBe(true));
    expect(t.shown().slice(-2)).toEqual(["a10", "+2 rows fewer"]);
  });

  it("drops the rest of a session that was deleted elsewhere", async () => {
    const t = setup({ home: run(7, "a") }, 5);
    await t.store.refresh();
    await t.store.showMore("home", "s:s1");
    expect(t.shown()).toHaveLength(9);
    t.servers.home!.drop("a6");
    t.servers.home!.drop("a7");
    await t.store.reload();
    expect(t.shown()).toEqual(["> s:s1", "a1", "a2", "a3", "a4", "a5"]);
  });

  it.each(["answers", "fails"])("an older Show more that %s late changes nothing you deleted meanwhile", async (how) => {
    const t = setup({ home: run(12, "a") }, 5);
    await t.store.refresh();
    const server = t.servers.home!;
    const { call } = server.client;
    let release = () => {};
    const gate = new Promise<void>((done) => (release = done));
    let first = true;
    server.client.call = (async (name: string, o?: { query?: { session?: string } }) => {
      const answer = call(name as never, o as never);
      if (!o?.query?.session || !first) return answer;
      first = false;
      await gate;
      if (how === "fails") throw new ApiError("offline", "Can't reach", 0);
      return answer;
    }) as never;
    const more = t.store.showMore("home", "s:s1");
    server.drop("a2");
    t.store.removed("home", "a2");
    await t.store.reload("home");
    release();
    await more;
    expect(t.shown()).not.toContain("a2");
    expect(t.shown()).toContain("a10");
    expect(t.store.getState().libs[0]?.reachable).toBe(true);
  });

  it("takes out of Starred at once what you unstar, and puts it back when the server refuses", async () => {
    const t = setup({ home: run(3, "a", { starred: true }) });
    await t.store.setFilter({ ...EMPTY_FILTER, star: true });
    await t.store.star("home", "a2", false);
    expect(t.shown()).toEqual(["> s:s1", "a1", "a3"]);
    const { client } = t.servers.home!;
    const { call } = client;
    client.call = ((name: string, o: never) =>
      name === "unstar" ? Promise.reject(new ApiError("internal", "No", 500)) : call(name as never, o)) as never;
    const refused = t.store.star("home", "a1", false);
    expect(t.shown()).toEqual(["> s:s1", "a3"]);
    await refused;
    expect(t.shown()).toEqual(["> s:s1", "a1", "a3"]);
    expect(t.store.getState().error).toBe("No.");
  });

  it("under Needs you, drops what was deleted elsewhere", async () => {
    const t = setup({ home: run(3, "a", { needs_you: true }) });
    await t.store.setFilter({ ...EMPTY_FILTER, need: true });
    t.servers.home!.drop("a1");
    t.servers.home!.put("a2", { needs_you: false });
    await t.store.reload();
    expect(t.shown()).toEqual(["> s:s1", "a2 done", "a3"]);
  });

  describe("the open artifact always shows", () => {
    const open = (id: string, over: Partial<LibraryRowOptions> = {}) => ({ always: [{ source: "home", id }], ...over });

    it("inside a group you folded, an old session and the Older line, under the nearest heading", async () => {
      const old = [1, 2].map((n) => libItem(`o${n}`, { session_id: `t${n}`, updated_at: NOW - 4 * DAY - n }));
      const t = setup({ home: [...run(2, "a"), ...old] });
      await t.store.refresh();
      expect(t.shown("client", open("a2", { folded: () => true }))).toEqual(["a2"]);
      expect(t.shown("client", open("o2"))).toEqual(["> s:s1", "a1", "a2", "older 2", "o2"]);
      t.store.toggleBox("home", "old:m:m1");
      expect(t.shown("client", open("o1"))).toEqual(["> s:s1", "a1", "a2", "older 2 open", "> s:t1", "o1", "> s:t2"]);
      // Shown already: not twice.
      expect(t.shown("client", open("a2")).filter((x) => x === "a2")).toHaveLength(1);
    });

    it("when it still waits behind Show", async () => {
      const t = setup({ home: run(1, "a") });
      await t.store.refresh();
      t.servers.home!.put("n1", { updated_at: NOW });
      await t.store.reload();
      expect(t.shown("client", open("n1"))).toEqual(["> s:s1", "a1", "n1"]);
      expect(t.store.getState().libs[0]?.view?.waiting).toHaveLength(1);
    });

    it("when its row wasn't loaded: fetched alone, in every grouping, until it is deleted", async () => {
      const t = setup({ home: [...run(9, "a"), libItem("z1", { session_id: "s2", updated_at: 5 })] }, 5);
      await t.store.refresh();
      t.store.reveal("home", "a8");
      await vi.waitFor(() => expect(t.shown("client", open("a8"))).toContain("a8"));
      expect(t.shown("client", open("a8"))).toEqual(["> s:s1", "a1", "a2", "a3", "a4", "a5", "a8", "+4 rows"]);
      t.store.reveal("home", "z1");
      await vi.waitFor(() => expect(t.shown("client", open("z1")).slice(-2)).toEqual(["> s:s2", "z1"]));
      expect(t.shown("none", open("z1")).at(-1)).toBe("z1");
      t.servers.home!.put("z1", { title: "Artifact z1, changed" });
      await t.store.refresh();
      expect(t.shown("client", open("z1"))).toContain("z1");
      t.servers.home!.drop("z1");
      await t.store.reload();
      expect(t.shown("client", open("z1"))).not.toContain("z1");
    });

    it("but not in a search or a filter it doesn't match", async () => {
      const t = setup({ home: run(9, "a") }, 5);
      await t.store.setFilter({ ...EMPTY_FILTER, q: "nothing" });
      const asked = t.servers.home!.asked.length;
      t.store.reveal("home", "a8");
      expect(t.servers.home!.asked).toHaveLength(asked);
      expect(t.shown("client", open("a8"))).toEqual([]);
    });
  });

  it("offers no rows that can't come while the server is out of reach", async () => {
    const t = setup({ home: run(12, "a") }, 6);
    await t.store.refresh();
    t.servers.home!.fail = new ApiError("offline", "Can't reach", 0);
    await t.store.reload();
    expect(t.shown().slice(-2)).toEqual(["a5", "+1 rows"]);
    expect(t.rows().find((r) => r.kind === "session")).toMatchObject({ waits: { total: 6 } });
  });
});
