import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { LibraryItem, LibraryQuery } from "@cadenza/app-transport/api";
import { fakeLibrary, libItem, yourItem } from "../test/library.ts";
import { hasBoxes, NO_FILTERS } from "./filters.ts";
import { buildSections, rowOrder } from "./sections.ts";
import { LibraryStore } from "./store.ts";
import { endsRecent } from "./view.ts";

const DAY = 24 * 3600_000;
const NOW = 100 * DAY;

const run = (n: number, prefix: string, extra: Partial<LibraryItem> = {}, at = NOW - 1_000) =>
  Array.from({ length: n }, (_, i) => libItem(`${prefix}${i + 1}`, { updated_at: at - i, ...extra }));

function setup(rows: LibraryItem[], o: { pageSize?: number; countsSessions?: boolean } = {}) {
  const server = fakeLibrary(rows, o);
  const store = new LibraryStore({ client: server.client, pageSize: o.pageSize ?? 50, debounceMs: 10, now: () => NOW });
  const sections = () => {
    const s = store.getState();
    const boxes = hasBoxes(s.filters, s.groupBy);
    return buildSections(s.items, s.groupBy, { counts: s.counts, beyond: s.starred, view: s.view, boxes });
  };
  return {
    server,
    store,
    sections,
    /** The rows on screen, in order. */
    shown: () => rowOrder(sections()).map((i) => i.id),
    waiting: () => store.getState().view.waiting.map((i) => i.id),
    box: (key: string) =>
      sections()
        .flatMap((s) => [...s.blocks, ...(s.older?.blocks ?? [])])
        .find((b) => b.key === key),
    older: () => sections().find((s) => s.older)?.older,
  };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("five rows, then more", () => {
  it("shows five of a session, five more in place, and five again", async () => {
    const t = setup([...run(12, "a"), ...run(2, "b", { session_id: "s2" }, NOW - 5_000)]);
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "a2", "a3", "a4", "a5", "b1", "b2"]);
    expect(t.box("s:s1")).toMatchObject({ more: 5, fewer: false, waits: { total: 12, unread: 0, needsYou: 0 } });
    await t.store.openBox("s:s1", 10);
    expect(t.shown().slice(8)).toEqual(["a9", "a10", "b1", "b2"]);
    expect(t.box("s:s1")).toMatchObject({ more: 2, fewer: true });
    t.store.closeBox("s:s1");
    expect(t.box("s:s1")?.items).toHaveLength(5);
  });

  it("limits Yours too, but never Starred", async () => {
    const mine = Array.from({ length: 7 }, (_, i) => yourItem(`y${i + 1}`, { updated_at: NOW - i }));
    const t = setup([...mine, ...run(6, "s", { starred: true })]);
    await t.store.reload();
    expect(t.shown()).toEqual(["s1", "s2", "s3", "s4", "s5", "s6", "y1", "y2", "y3", "y4", "y5"]);
    expect(t.box("yours")).toMatchObject({ more: 2 });
  });

  it("has no limits while searching or filtering, or with Group by None", async () => {
    const t = setup(run(8, "a", { needs_you: true }));
    t.store.setFilters({ ...NO_FILTERS, need: true });
    await vi.runAllTimersAsync();
    expect(t.shown()).toHaveLength(8);
    t.store.setFilters({ ...NO_FILTERS, q: "Artifact" });
    await vi.runAllTimersAsync();
    expect(t.shown()).toHaveLength(8);
    for (const { id } of t.server.rows) t.server.put(id, { needs_you: false });
    t.store.setFilters(NO_FILTERS);
    await vi.runAllTimersAsync();
    expect(t.shown()).toHaveLength(5);
    t.store.setGroupBy("none");
    expect(t.shown()).toHaveLength(8);
  });

  it("fetches the rest of one session alone, and keeps it over a reload", async () => {
    const t = setup([...run(3, "b", { session_id: "s2" }, NOW), ...run(12, "a")], { pageSize: 6 });
    await t.store.reload();
    expect(t.box("s:s1")).toMatchObject({ more: 5, waits: { total: 12 } });
    expect(t.box("s:s1")?.items).toHaveLength(3);
    await t.store.openBox("s:s1", 10);
    expect(t.server.asked.at(-1)).toMatchObject({ session: "s1" });
    expect(t.box("s:s1")?.items.map((i) => i.id)).toEqual(run(10, "a").map((i) => i.id));
    expect(t.store.getState().next).toBe("after:a3");
    await t.store.reload();
    expect(t.box("s:s1")?.items).toHaveLength(10);
    expect(t.waiting()).toEqual([]);
  });

  it("keeps the button when the rest can't be fetched, and the next tap works", async () => {
    const t = setup(run(12, "a"), { pageSize: 5 });
    await t.store.reload();
    t.server.fail = new ApiError("offline", "Can't reach", 0);
    await t.store.openBox("s:s1", 10);
    expect(t.store.getState().error?.message).toBe("Can't reach");
    expect(t.box("s:s1")).toMatchObject({ more: 5 });
    t.server.fail = undefined;
    await t.store.openBox("s:s1", 10);
    expect(t.store.getState().error).toBeUndefined();
    expect(t.box("s:s1")?.items).toHaveLength(10);
  });

  it("counts whole sessions from the server, and only loaded rows with an older server", async () => {
    const rows = [...run(6, "a", { unread: true }), ...run(6, "c", { needs_you: true }, NOW - 5_000)];
    const now = setup(rows, { pageSize: 8 });
    await now.store.reload();
    expect(now.box("s:s1")?.waits).toEqual({ total: 12, unread: 6, needsYou: 6 });
    const old = setup(rows, { pageSize: 8, countsSessions: false });
    await old.store.reload();
    expect(old.box("s:s1")?.waits).toEqual({ total: 8, unread: 6, needsYou: 2 });
  });
});

describe("old sessions", () => {
  const old = (n: number) =>
    Array.from({ length: n }, (_, i) => libItem(`o${i + 1}`, { session_id: `old${i + 1}`, updated_at: NOW - 3 * DAY - i }));

  it("folds sessions without news for three days under one line, unless something needs you", async () => {
    const rows = [libItem("new", { updated_at: NOW - 3 * DAY + 1 }), ...old(7)];
    rows.push(libItem("ask", { session_id: "asks", updated_at: NOW - 9 * DAY, needs_you: true }));
    rows[1] = { ...rows[1]!, unread: true };
    const t = setup(rows);
    await t.store.reload();
    expect(t.shown()).toEqual(["new", "ask"]);
    expect(t.older()).toMatchObject({ count: "7", open: false, waits: { total: 7, unread: 1, needsYou: 0 } });
    t.store.toggleBox(t.older()!.key);
    expect(t.older()).toMatchObject({ open: true, more: 2 });
    expect(t.older()!.blocks.map((b) => b.open)).toEqual([false, false, false, false, false]);
    t.store.toggleBox("s:old2");
    expect(t.shown()).toEqual(["new", "ask", "o2"]);
    t.store.toggleBox("s:old2");
    expect(t.shown()).toEqual(["new", "ask"]);
  });

  it("says 9+ while the library has more pages", async () => {
    const t = setup(old(12), { pageSize: 9 });
    await t.store.reload();
    expect(t.older()?.count).toBe("9+");
  });

  it("keeps an old session under the line when news come, until the order is made new", async () => {
    const t = setup([libItem("a1", { updated_at: NOW }), ...old(2)]);
    await t.store.reload();
    t.server.put("o1", { updated_at: NOW, unread: true });
    await t.store.reload();
    expect(t.older()).toMatchObject({ count: "2", waits: { unread: 1 } });
    t.store.sort();
    expect(t.older()?.count).toBe("1");
  });

  it.each([true, false])("brings an old session out in its place when it starts to need you (counted: %s)", async (countsSessions) => {
    const t = setup([libItem("a1", { updated_at: NOW }), ...old(3)], { countsSessions });
    await t.store.reload();
    // Opened and closed again by hand before.
    t.store.toggleBox("s:old2");
    t.store.toggleBox("s:old2");
    t.server.put("o2", { updated_at: NOW + 1, needs_you: true });
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "o2"]);
    expect(t.older()?.count).toBe("2");
    // Answered: it doesn't fold away under your finger.
    t.server.put("o2", { needs_you: false });
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "o2"]);
  });

  it("opens far enough for the artifact that is open", async () => {
    const t = setup([...run(12, "a"), ...old(7)]);
    await t.store.reload();
    t.store.reveal("a7");
    expect(t.box("s:s1")?.items).toHaveLength(10);
    t.store.closeBox("s:s1", "a7");
    expect(t.shown()).toContain("a7");
    t.store.reveal("o6");
    expect(t.shown()).toContain("o6");
    const view = t.store.getState().view;
    t.store.reveal("o6");
    t.store.reveal("not-loaded");
    expect(t.store.getState().view).toBe(view);
  });
});

describe("rows stay where they are", () => {
  it("changes rows in place and keeps new ones behind the button", async () => {
    const t = setup([...run(3, "a"), ...run(1, "b", { session_id: "s2" }, NOW - 5_000)]);
    await t.store.reload();
    t.server.put("b1", { updated_at: NOW, title: "Changed", unread: true });
    t.server.put("n1", { updated_at: NOW + 1 });
    t.server.put("n2", { updated_at: NOW + 2 });
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "a2", "a3", "b1"]);
    expect(t.store.getState().items[3]).toMatchObject({ title: "Changed", unread: true });
    expect(t.waiting()).toEqual(["n2", "n1"]);
    // Headings count at once what waits behind the button; no button of the box offers it.
    expect(t.box("s:s1")).toMatchObject({ waits: { total: 5 }, more: 0 });
    expect(t.store.sort()?.id).toBe("n2");
    expect(t.shown()).toEqual(["n2", "n1", "a1", "a2", "a3", "b1"]);
    expect(t.waiting()).toEqual([]);
  });

  it("retains waiting rows for text alone, not a change of filters", async () => {
    const t = setup(run(2, "a"));
    await t.store.reload();
    t.server.put("new", { updated_at: NOW });
    await t.store.reload();
    expect(t.waiting()).toEqual(["new"]);
    t.store.setFilters({ ...NO_FILTERS, q: "a" });
    expect.soft(t.waiting()).toEqual(["new"]);
    t.store.setFilters({ ...NO_FILTERS, need: true });
    expect(t.waiting()).toEqual([]);
    await vi.runAllTimersAsync();
    expect(t.waiting()).toEqual([]);
  });

  it("shows the first rows of an empty list without the button", async () => {
    const t = setup([]);
    await t.store.reload();
    t.server.put("n1");
    await t.store.reload();
    expect(t.store.getState().items.map((i) => i.id)).toEqual(["n1"]);
    expect(t.waiting()).toEqual([]);
  });

  it("does not call rows of further pages new", async () => {
    const t = setup(run(6, "a"), { pageSize: 3 });
    await t.store.reload();
    t.server.drop("a2");
    await t.store.reload();
    expect(t.store.getState().items.map((i) => i.id)).toEqual(["a1", "a3", "a4"]);
    await t.store.loadMore();
    expect(t.store.getState().items.map((i) => i.id)).toEqual(["a1", "a3", "a4", "a5", "a6"]);
    expect(t.waiting()).toEqual([]);
  });

  it("makes the order new when a filter changes", async () => {
    const t = setup(run(2, "a"));
    await t.store.reload();
    t.server.put("n1", { updated_at: NOW });
    await t.store.reload();
    t.store.setFilters({ ...NO_FILTERS, who: "agents" });
    await vi.runAllTimersAsync();
    expect(t.shown()).toEqual(["n1", "a1", "a2"]);
  });

  it("keeps the old order when a reload fails", async () => {
    const t = setup(run(2, "a"));
    await t.store.reload();
    const { view } = t.store.getState();
    t.server.fail = new ApiError("offline", "Can't reach", 0);
    await t.store.reload();
    expect(t.store.getState().view).toBe(view);
  });
});

describe("under Needs you", () => {
  async function asks() {
    const t = setup(run(3, "a", { needs_you: true, open_questions: 1 }));
    t.store.setFilters({ ...NO_FILTERS, need: true });
    await vi.runAllTimersAsync();
    return t;
  }

  it("clears the mention prompt on a Done row", async () => {
    const t = setup(run(1, "a", { needs_you: true, review_mentions: true }));
    t.store.setFilters({ ...NO_FILTERS, need: true });
    await vi.runAllTimersAsync();
    t.server.put("a1", { needs_you: false, review_mentions: undefined });
    await t.store.reload();
    expect(t.store.getState().view.done).toEqual(["a1"]);
    expect(t.store.getState().items[0]?.review_mentions).toBeUndefined();
  });

  it("keeps an answered row in its place as Done until the order is made new", async () => {
    const t = await asks();
    t.server.put("a2", { needs_you: false, open_questions: 0 });
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "a2", "a3"]);
    expect(t.store.getState().view.done).toEqual(["a2"]);
    expect(t.store.getState().items[1]).toMatchObject({ needs_you: false, open_questions: 0 });
    t.server.put("a2", { needs_you: true, updated_at: NOW });
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "a2", "a3"]);
    expect(t.store.getState().view.done).toEqual([]);
    t.server.put("a2", { needs_you: false });
    await t.store.reload();
    t.store.sort();
    expect(t.shown()).toEqual(["a1", "a3"]);
  });

  it("drops what was deleted or archived elsewhere, also a row that is Done, and keeps what it can't ask about", async () => {
    const t = await asks();
    t.server.drop("a1");
    t.server.put("a2", { needs_you: false });
    await t.store.reload();
    expect(t.shown()).toEqual(["a2", "a3"]);
    expect(t.store.getState().view.done).toEqual(["a2"]);
    t.server.put("a2", { status: "archived" });
    await t.store.reload();
    expect(t.shown()).toEqual(["a3"]);
    t.server.put("a3", { needs_you: false });
    const { call } = t.server.client;
    vi.spyOn(t.server.client, "call").mockImplementation(((name: string, o: never) =>
      name === "thread-view" ? Promise.reject(new ApiError("internal", "Broken", 500)) : call(name as never, o)) as never);
    await t.store.reload();
    expect(t.store.getState().view.done).toEqual(["a3"]);
  });

  it("drops at once what you archive or delete yourself", async () => {
    const t = await asks();
    t.store.removed("a2");
    expect(t.shown()).toEqual(["a1", "a3"]);
    t.server.drop("a2");
    await vi.runAllTimersAsync();
    expect(t.shown()).toEqual(["a1", "a3"]);
    expect(t.store.getState().view.done).toEqual([]);
  });
});

describe("the rest of a box", () => {
  it("leaves a row that came meanwhile behind the button", async () => {
    const t = setup([...run(12, "a"), libItem("b1", { session_id: "s2", updated_at: NOW - DAY })], { pageSize: 5 });
    await t.store.reload();
    t.server.put("new", { updated_at: NOW });
    await t.store.openBox("s:s1", 10);
    expect(t.waiting()).toEqual(["new"]);
    expect(t.shown()).not.toContain("new");
    await t.store.reload();
    expect(t.waiting()).toEqual(["new"]);
  });

  it("never reaches the next account's library", async () => {
    const t = setup(run(8, "a"), { pageSize: 5 });
    await t.store.reload();
    let release = () => {};
    const held = new Promise<void>((ok) => (release = ok));
    const { call } = t.server.client;
    t.server.client.call = (async (name: string, o: never) => {
      const answer = await call(name as never, o);
      await held;
      return answer;
    }) as never;
    const late = t.store.openBox("s:s1", 10);
    t.store.stop();
    t.server.client.call = call;
    t.server.rows = run(1, "b", { session_id: "s2" });
    await t.store.reload();
    const asked = t.server.asked.length;
    release();
    await late;
    expect(t.shown()).toEqual(["b1"]);
    expect(t.server.asked).toHaveLength(asked);
  });

  it.each(["openBox", "loadMore"] as const)("doesn't show the last account's failure to the next one (%s)", async (what) => {
    const t = setup(run(8, "a"), { pageSize: 5 });
    await t.store.reload();
    t.server.fail = new ApiError("offline", "Can't reach", 0);
    const late = what === "openBox" ? t.store.openBox("s:s1", 10) : t.store.loadMore();
    t.store.stop();
    await late;
    expect(t.store.getState().error).toBeUndefined();
  });

  it("leaves when it was deleted elsewhere and the library now fits its pages", async () => {
    const t = setup(run(7, "a"), { pageSize: 5 });
    await t.store.reload();
    await t.store.openBox("s:s1", 10);
    expect(t.shown()).toHaveLength(7);
    t.server.drop("a6");
    t.server.drop("a7");
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "a2", "a3", "a4", "a5"]);
  });

  it("stays when it arrives while the list is being reloaded", async () => {
    const t = setup(run(12, "a"), { pageSize: 5 });
    await t.store.reload();
    let more: Promise<void> | undefined;
    t.server.meanwhile = () => {
      t.server.meanwhile = undefined;
      more = t.store.openBox("s:s1", 10);
    };
    await t.store.reload();
    await more;
    expect(t.shown()).toHaveLength(10);
  });

  it("doesn't bring back what you delete while it is on its way", async () => {
    const t = setup(run(12, "a"), { pageSize: 5 });
    await t.store.reload();
    t.server.meanwhile = () => {
      t.server.meanwhile = undefined;
      t.server.drop("a2");
      t.store.removed("a2");
    };
    await t.store.openBox("s:s1", 10);
    expect(t.shown()).not.toContain("a2");
    expect(t.shown()).toContain("a10");
  });
});

describe("what you do yourself", () => {
  it("puts what you star above a star further down than the page, which keeps its place", async () => {
    const t = setup([...run(5, "a"), ...run(2, "b", { starred: true }, NOW - 2_000)], { pageSize: 5 });
    await t.store.reload();
    await t.store.setStar("a1", true);
    expect(t.shown().slice(0, 3)).toEqual(["a1", "b1", "b2"]);
    t.server.put("a1", { starred: true });
    t.server.put("b2", { updated_at: NOW - 1_900 });
    await t.store.reload();
    expect(t.shown().slice(0, 3)).toEqual(["a1", "b1", "b2"]);
  });

  it("read before a reload that failed, still shows what is new later", async () => {
    const t = setup(run(1, "a", { unread: true }));
    await t.store.reload();
    t.server.fail = new ApiError("offline", "Can't reach", 0);
    const failing = t.store.reload();
    t.store.markSeen("a1");
    await failing;
    t.server.fail = undefined;
    t.server.put("a1", { updated_at: NOW, unread: true });
    await t.store.reload();
    expect(t.store.getState().items[0]?.unread).toBe(true);
  });

  it("leaves Starred at once when you unstar it, and is back in its place when the server refuses", async () => {
    const t = setup(run(3, "a", { starred: true }));
    t.store.setFilters({ ...NO_FILTERS, star: true });
    await vi.runAllTimersAsync();
    await t.store.setStar("a2", false);
    expect(t.shown()).toEqual(["a1", "a3"]);
    const { call } = t.server.client;
    vi.spyOn(t.server.client, "call").mockImplementation(((name: string, o: never) =>
      name === "unstar" ? Promise.reject(new ApiError("internal", "No", 500)) : call(name as never, o)) as never);
    await expect(t.store.setStar("a1", false)).rejects.toThrow("No");
    expect(t.shown()).toEqual(["a1", "a3"]);
    expect(t.store.getState().items[0]?.starred).toBe(true);
  });

  it("unstarred under Starred, Undo puts it back in its place at once, and no answer makes it wait as new", async () => {
    const t = setup(run(3, "a", { starred: true }));
    const { call } = t.server.client;
    let refuse = false;
    vi.spyOn(t.server.client, "call").mockImplementation((async (name: string, o: { params: { id: string } }) => {
      if (name !== "star" && name !== "unstar") return call(name as never, o as never);
      if (refuse) throw new ApiError("internal", "No", 500);
      t.server.put(o.params.id, { starred: name === "star" });
      return undefined;
    }) as never);
    t.store.setFilters({ ...NO_FILTERS, star: true });
    await vi.runAllTimersAsync();
    await t.store.setStar("a2", false);
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "a3"]);

    const undo = t.store.setStar("a2", true);
    expect(t.shown()).toEqual(["a1", "a2", "a3"]);
    await undo;
    await t.store.reload();
    expect([t.shown(), t.waiting()]).toEqual([["a1", "a2", "a3"], []]);

    // An answer from before the server knew of the Undo takes the row off once more: the next one brings it back.
    await t.store.setStar("a2", false);
    await t.store.setStar("a2", true);
    t.server.put("a2", { starred: false });
    await t.store.reload();
    t.server.put("a2", { starred: true });
    await t.store.reload();
    expect([t.shown(), t.waiting()]).toEqual([["a1", "a2", "a3"], []]);

    // Refused, it is gone again.
    await t.store.setStar("a2", false);
    refuse = true;
    await expect(t.store.setStar("a2", true)).rejects.toThrow("No");
    expect(t.shown()).toEqual(["a1", "a3"]);
  });

  it("leaves the list when you archive it, also one of archived ones when you restore it", async () => {
    const t = setup(run(2, "a"));
    await t.store.reload();
    t.store.archived("a1", true);
    expect(t.shown()).toEqual(["a2"]);
    t.store.setFilters({ ...NO_FILTERS, also: ["archived"] });
    await vi.runAllTimersAsync();
    t.store.archived("a2", false);
    expect(t.shown()).toEqual(["a1"]);
    // Undo: back at once, in its place.
    t.store.archived("a2", true);
    await vi.runAllTimersAsync();
    expect(t.shown()).toEqual(["a1", "a2"]);
  });

  it("stays away when a reload from before it answers late", async () => {
    const t = setup(run(3, "a"));
    await t.store.reload();
    t.server.meanwhile = () => {
      t.server.meanwhile = undefined;
      t.store.removed("a2");
      t.server.drop("a2");
    };
    await t.store.reload();
    expect(t.shown()).toEqual(["a1", "a3"]);
    t.store.sort();
    expect(t.shown()).toEqual(["a1", "a3"]);
    await vi.runAllTimersAsync();
    expect(t.shown()).toEqual(["a1", "a3"]);
  });

  it("comes back to its place at once after Undo", async () => {
    const t = setup(run(3, "a"));
    await t.store.reload();
    const row = t.server.rows.find((r) => r.id === "a2")!;
    t.store.removed("a2");
    t.server.drop("a2");
    await vi.runAllTimersAsync();
    t.server.put("a2", row);
    t.store.returned("a2");
    await vi.runAllTimersAsync();
    expect(t.shown()).toEqual(["a1", "a2", "a3"]);
    expect(t.waiting()).toEqual([]);
  });

  it("puts what you star on top of Starred, and leaves its session's numbers", async () => {
    const t = setup([...run(3, "a"), libItem("s1", { starred: true, updated_at: NOW })]);
    await t.store.reload();
    await t.store.setStar("a3", true);
    expect(t.shown()).toEqual(["a3", "s1", "a1", "a2"]);
    expect(t.box("s:s1")?.waits?.total).toBe(2);
    t.server.put("a3", { starred: true });
    await t.store.reload();
    expect(t.shown()).toEqual(["a3", "s1", "a1", "a2"]);
  });
});

describe("the open artifact", () => {
  it("is fetched alone when it isn't loaded, keeps its row over a new order, and goes when it is deleted", async () => {
    const t = setup(run(9, "a"), { pageSize: 5 });
    await t.store.reload();
    t.store.reveal("a9");
    await vi.runAllTimersAsync();
    expect(t.store.getState().view.open).toMatchObject({ id: "a9", unread: false });
    expect(t.store.getState().next).toBe("after:a5");
    t.store.setFilters({ ...NO_FILTERS, need: true });
    t.store.setFilters(NO_FILTERS);
    await vi.runAllTimersAsync();
    expect(t.store.getState().view.open?.id).toBe("a9");
    t.server.drop("a9");
    await t.store.reload();
    expect(t.store.getState().view.open).toBeUndefined();
  });

  it("is found also by a title of signs, which no search finds", async () => {
    const t = setup(run(9, "a"), { pageSize: 5 });
    t.server.put("a9", { title: "???" });
    await t.store.reload();
    t.store.reveal("a9");
    await vi.runAllTimersAsync();
    expect(t.server.asked.at(-1)?.q).toBeUndefined();
    expect(t.store.getState().view.open?.id).toBe("a9");
  });

  it("is found below the newest 200, also when many have its title", async () => {
    for (const title of ["???", "Weekly report"]) {
      const t = setup(run(201, "a", { title }), { pageSize: 5 });
      await t.store.reload();
      t.store.reveal("a201");
      await vi.runAllTimersAsync();
      expect(t.store.getState().view.open?.id).toBe("a201");
    }
  });

  it("is the last one you opened, whichever answers first", async () => {
    const t = setup(run(9, "a"), { pageSize: 5 });
    await t.store.reload();
    t.store.reveal("a9");
    t.store.reveal("a8");
    await vi.runAllTimersAsync();
    expect(t.store.getState().view.open?.id).toBe("a8");
    // Left again: nobody asks about it any more.
    t.store.reveal();
    expect(t.store.getState().view.open).toBeUndefined();
  });
});

describe("the end of the pages", () => {
  it("is recent while other new work can follow, not among old sessions or at the end", async () => {
    const t = setup([...run(6, "a"), ...run(6, "o", {}, NOW - 4 * DAY)], { pageSize: 5 });
    await t.store.reload();
    const recent = () => endsRecent(t.store.getState().view, NOW);
    expect(recent()).toBe(true);
    await t.store.loadMore();
    expect(recent()).toBe(false);
    await t.store.loadMore();
    expect(t.store.getState().next).toBeUndefined();
    expect(recent()).toBe(false);
  });
});

describe("a new order with rows below the first page", () => {
  /** Two starred rows and one that needs you lie below the page of five. */
  const rows = () => [
    ...run(5, "a", { session_id: undefined }),
    ...run(2, "s", { starred: true }, NOW - 5_000),
    libItem("n1", { needs_you: true, session_id: undefined, updated_at: NOW - 9_000 }),
  ];
  /** What each change of the store showed, once it had rows. */
  function watch(t: ReturnType<typeof setup>) {
    const seen: string[] = [];
    t.store.subscribe((s) => {
      const line = [...s.starred, ...s.view.needing, ...s.items].map((i) => i.id).join(" ");
      if (s.ready && seen.at(-1) !== line) seen.push(line);
    });
    return seen;
  }
  /** Holds back the requests for starred rows and rows that need you. */
  function holdBelow(t: ReturnType<typeof setup>) {
    let open = () => {};
    const gate = new Promise<void>((done) => (open = done));
    const call = t.server.client.call as (name: string, o?: { query?: LibraryQuery }) => Promise<unknown>;
    t.server.client.call = (async (name: string, o?: { query?: LibraryQuery }) => {
      if (o?.query?.star || o?.query?.need) await gate;
      return call(name, o);
    }) as typeof t.server.client.call;
    return open;
  }
  const WHOLE = "s1 s2 n1 a1 a2 a3 a4 a5";

  it("shows the starred rows and those that need you together with the others", async () => {
    const t = setup(rows(), { pageSize: 5 });
    const seen = watch(t);
    await t.store.reload();
    expect(seen).toEqual([WHOLE]);
  });

  it("waits for them 3 seconds at most, also when changes ask again meanwhile", async () => {
    const t = setup(rows(), { pageSize: 5 });
    let now = NOW;
    const store = new LibraryStore({ client: t.server.client, pageSize: 5, debounceMs: 10, now: () => now });
    const open = holdBelow(t);
    const pass = async (ms: number) => {
      for (let left = ms; left > 0; left -= 10) {
        now += 10;
        await vi.advanceTimersByTimeAsync(10);
      }
    };
    void store.reload();
    await pass(2_000);
    store.changed();
    await pass(900);
    expect(store.getState().ready).toBe(false);
    await pass(100);
    expect(store.getState().ready).toBe(true);
    expect(store.getState().starred).toEqual([]);
    open();
    await pass(10);
    expect(store.getState().starred.map((i) => i.id)).toEqual(["s1", "s2"]);
    expect(store.getState().view.needing.map((i) => i.id)).toEqual(["n1"]);
  });
});

describe("the next page while the list is brought up to date", () => {
  /** Holds back requests for a next page: each waits for its own go. */
  function holdPages(t: ReturnType<typeof setup>) {
    const waits: (() => void)[] = [];
    const call = t.server.client.call as (name: string, o?: { query?: LibraryQuery }) => Promise<unknown>;
    t.server.client.call = (async (name: string, o?: { query?: LibraryQuery }) => {
      const answer = await call(name, o);
      if (o?.query?.cursor) await new Promise<void>((go) => waits.push(go));
      return answer;
    }) as typeof t.server.client.call;
    return waits;
  }
  const flat = (rows: LibraryItem[]) => {
    const t = setup(rows, { pageSize: 5 });
    t.store.setGroupBy("none");
    return t;
  };

  it("comes under the rows also when something new arrived meanwhile", async () => {
    const t = flat(run(12, "a", {}, NOW - 4 * DAY));
    await t.store.reload();
    const waits = holdPages(t);
    const more = t.store.loadMore();
    await vi.waitFor(() => expect(waits).toHaveLength(1));
    t.server.put("new", { updated_at: NOW });
    const quiet = t.store.reload();
    await vi.waitFor(() => expect(waits).toHaveLength(2));
    waits[1]?.(); // the reload's own second page
    await quiet;
    expect(t.waiting()).toEqual(["new"]);
    waits[0]?.();
    await more;
    expect(t.shown()).toEqual(run(10, "a").map((i) => i.id));
    expect(t.store.getState().loadingMore).toBe(false);
  });

  it("doesn't bring back what you deleted meanwhile", async () => {
    const t = flat(run(12, "a", {}, NOW - 4 * DAY));
    await t.store.reload();
    const waits = holdPages(t);
    const more = t.store.loadMore();
    await vi.waitFor(() => expect(waits).toHaveLength(1));
    t.server.drop("a7");
    t.store.removed("a7");
    waits[0]?.();
    await vi.waitFor(() => expect(waits).toHaveLength(2));
    waits[1]?.();
    await more;
    expect(t.shown()).toEqual([1, 2, 3, 4, 5, 6, 8, 9, 10, 11].map((n) => `a${n}`));
  });
});

describe("how much is unread in a computer", () => {
  it("is said for all of it or not at all", async () => {
    const old = (n: number) => run(2, `o${n}x`, { session_id: `old${n}`, unread: true }, NOW - (4 + n) * DAY);
    const t = setup([...run(3, "a", { unread: true }), ...old(1), ...old(2)], { pageSize: 5 });
    await t.store.reload();
    const said = () => ({ all: t.sections()[0]?.waits, older: t.older()?.waits.unread });
    expect(said()).toEqual({ all: { total: 7, unread: 0, needsYou: 0 }, older: 0 });
    await t.store.loadMore();
    expect(said()).toEqual({ all: { total: 7, unread: 7, needsYou: 0 }, older: 4 });
  });

  it("is said before the last page where its sessions' counts cover it", async () => {
    const t = setup(run(12, "a", { unread: true }), { pageSize: 5 });
    await t.store.reload();
    expect(t.store.getState().next).toBeTruthy();
    expect(t.sections()[0]?.waits).toEqual({ total: 12, unread: 12, needsYou: 0 });
  });
});
