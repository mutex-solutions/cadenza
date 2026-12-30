// The library by date: which heading a row stands under, and that it stays there until the order is made new.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { fakeLibrary, libItem } from "../test/library.ts";
import { LIBRARY_ROWS, ROWS_NOW } from "../test/libraryRows.ts";
import { newsIn } from "./news.ts";
import { hasBoxes, NO_FILTERS, type GroupBy } from "./filters.ts";
import { libraryRows, type SourceLibrary } from "./rows.ts";
import { buildSections } from "./sections.ts";
import { dayKey, dayTitle, toShow } from "./spots.ts";
import { LibraryStore } from "./store.ts";

const MIN = 60_000;

async function setup(rows: readonly LibraryItem[] = LIBRARY_ROWS, groupBy: GroupBy = "date") {
  let now = ROWS_NOW;
  const server = fakeLibrary([...rows]);
  const store = new LibraryStore({ client: server.client, groupBy, debounceMs: 10, now: () => now });
  await store.reload();
  return {
    server,
    store,
    later: (ms: number) => (now += ms),
    /** Each heading with the ids of its rows. */
    shown: () => {
      const s = store.getState();
      const boxes = hasBoxes(s.filters, s.groupBy);
      const sections = buildSections(s.items, s.groupBy, { counts: s.counts, beyond: s.starred, view: s.view, boxes, now });
      return Object.fromEntries(sections.map((sec) => [sec.title, sec.blocks.flatMap((b) => b.items.map((i) => i.id))]));
    },
    waiting: () => toShow(store.getState().view, groupBy).map((i) => i.id),
    news: () => newsIn(store.getState()),
  };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("the headings", () => {
  it.each<[string, Date, string]>([
    ["this morning", new Date(2026, 11, 27, 0), "Today"],
    ["the last minute of the day before", new Date(2026, 11, 26, 23, 59), "Yesterday"],
    ["two days ago", new Date(2026, 11, 25, 23, 59), "Last 7 days"],
    ["seven days ago", new Date(2026, 11, 20), "Last 7 days"],
    ["eight days ago", new Date(2026, 11, 19, 23, 59), "December 2026"],
    ["last year", new Date(2025, 11, 31), "December 2025"],
  ])("%s", (_when, at, want) => {
    expect(dayTitle(dayKey(at.getTime(), ROWS_NOW))).toBe(want);
  });

  it("goes by the calendar, also over a night when the clocks change", () => {
    for (const [month, date] of [
      [2, 29],
      [9, 25],
      [2, 8],
      [10, 1],
    ] as const) {
      const now = new Date(2026, month, date, 12).getTime();
      expect(dayKey(new Date(2026, month, date - 1, 0, 1).getTime(), now)).toBe("d:yesterday");
      expect(dayKey(new Date(2026, month, date - 7, 0, 1).getTime(), now)).toBe("d:week");
    }
  });

  it("puts what needs you first, then Starred, then the days, each artifact once", async () => {
    const t = await setup();
    const shown = t.shown();
    expect(Object.keys(shown)).toEqual(["Needs you", "Starred", "Today", "Yesterday", "Last 7 days", "December 2026", "November 2026"]);
    expect(shown["Needs you"]).toEqual(["a0", "a4", "a9", "a17", "a27"]);
    expect(shown["Starred"]).toEqual(["a10", "a14", "a23", "a33"]);
    expect(shown["Today"]).toEqual(["a1", "a2", "a3", "a5", "a6"]);
    await t.store.openBox("d:need", 10);
    expect(t.shown()["Needs you"]).toHaveLength(6);
    const all = Object.values(t.shown()).flat();
    expect(new Set(all).size).toBe(all.length);
  });

  it("is one list while a search or a filter narrows it", async () => {
    const t = await setup();
    t.store.setFilters({ ...NO_FILTERS, need: true });
    await vi.advanceTimersByTimeAsync(20);
    expect(t.shown()).toEqual({ "": ["a0", "a4", "a9", "a17", "a27", "a28"] });
  });
});

describe("more needs you than the list without a filter holds", () => {
  const asking = (n: number) =>
    Array.from({ length: n }, (_, i) => libItem(`n${i + 1}`, { needs_you: true, session_id: undefined, updated_at: ROWS_NOW - i }));
  /** The heading Needs you once `rows` of its rows were asked for, and what the phone puts under them. */
  async function opened(rows: readonly LibraryItem[], n: number) {
    const t = await setup(rows);
    await t.store.openBox("d:need", n);
    const { items, view, counts } = t.store.getState();
    const [block] = buildSections(items, "date", { view, boxes: true, now: ROWS_NOW })[0]?.blocks ?? [];
    const lib: SourceLibrary = {
      source: { id: "h", name: "H", host: "h" },
      signedIn: true,
      reachable: true,
      items,
      view,
      counts,
      machines: [],
    };
    const line = libraryRows([lib], "date", { now: ROWS_NOW, limited: true }).find((r) => r.kind === "more");
    return { ...t, block, line };
  }

  it("says at the end of its rows how many there are, and not while Show more has some", async () => {
    const { block, line } = await opened(asking(210), 200);
    expect(block?.items).toHaveLength(200);
    expect(block).toMatchObject({ more: 0, all: 210 });
    expect(line).toMatchObject({ box: "d:need", more: 0, all: 210 });
    const before = await opened(asking(210), 195);
    expect(before.block?.more).toBe(5);
    expect(before.block?.all).toBeUndefined();
    expect(before.line).not.toHaveProperty("all");
  });

  it("says nothing when every one of them is there", async () => {
    // Below them lie others, so the pages end before the library does.
    const others = Array.from({ length: 60 }, (_, i) => libItem(`o${i}`, { updated_at: ROWS_NOW + 1 + i }));
    const { block, store } = await opened([...asking(200), ...others], 200);
    expect(store.getState().next).toBeTruthy();
    expect(block?.items).toHaveLength(200);
    expect(block?.all).toBeUndefined();
  });

  it("goes once the pages reach the last of them", async () => {
    const t = await opened(asking(210), 200);
    while (t.store.getState().next) await t.store.loadMore();
    await t.store.openBox("d:need", 210);
    const { items, view } = t.store.getState();
    const [block] = buildSections(items, "date", { view, boxes: true, now: ROWS_NOW })[0]?.blocks ?? [];
    expect(block?.items).toHaveLength(210);
    expect(block?.all).toBeUndefined();
  });
});

describe("a row stays under its heading", () => {
  it("when it changes, until Show makes the order new", async () => {
    const t = await setup();
    t.later(5 * MIN);
    t.server.put("a7", { updated_at: ROWS_NOW + MIN, posts: 2, unread: true });
    await t.store.reload();
    expect(t.shown()["Yesterday"]).toContain("a7");
    expect(t.waiting()).toEqual(["a7"]);
    t.store.sort();
    expect(t.shown()["Today"]?.[0]).toBe("a7");
    expect(t.shown()["Yesterday"]).not.toContain("a7");
    expect(t.waiting()).toEqual([]);
  });

  it("when you answer it, and does not call your own answer news", async () => {
    const t = await setup();
    t.server.put("a4", { updated_at: ROWS_NOW + MIN, needs_you: false, open_questions: 0 });
    await t.store.reload();
    expect(t.shown()["Needs you"]).toContain("a4");
    expect(t.store.getState().view.done).toContain("a4");
    expect(t.waiting()).toEqual([]);
    t.store.sort();
    expect(t.shown()["Needs you"]).not.toContain("a4");
    expect(t.store.getState().view.done).not.toContain("a4");
  });

  it("and a new artifact waits behind Show with those that changed", async () => {
    const t = await setup();
    t.server.put("new", { updated_at: ROWS_NOW + 2 * MIN, unread: true });
    t.server.put("a7", { updated_at: ROWS_NOW + MIN, unread: true });
    await t.store.reload();
    expect(t.waiting()).toEqual(["new", "a7"]);
    expect(t.news()).toEqual({ fresh: 1, changed: 1 });
  });

  it("and calls new only what is new: not one that changed, nor one that comes up in a later version", async () => {
    const t = await setup();
    t.server.put("a7", { updated_at: ROWS_NOW + MIN, unread: true });
    await t.store.reload();
    expect(t.news()).toEqual({ fresh: 0, changed: 1 });
    t.server.put("from-further-down", { updated_at: ROWS_NOW + 2 * MIN, posts: 3, unread: true });
    await t.store.reload();
    expect(t.news()).toEqual({ fresh: 0, changed: 2 });
  });

  it("counts a waiting version 2 as changed, not fresh", async () => {
    const t = await setup();
    t.server.put("second", { updated_at: ROWS_NOW + MIN, posts: 2, unread: true });
    await t.store.reload();
    expect(t.waiting()).toEqual(["second"]);
    expect(t.news()).toEqual({ fresh: 0, changed: 1 });
  });

  it("by client only new artifacts wait there, as before", async () => {
    const t = await setup(LIBRARY_ROWS, "client");
    t.server.put("a7", { updated_at: ROWS_NOW + MIN, unread: true });
    await t.store.reload();
    expect(t.waiting()).toEqual([]);
  });
});

it("asks for no counts of sessions by date", async () => {
  const t = await setup();
  expect(t.server.asked.every((q) => !q.sessions)).toBe(true);
});

it("with several sources, what needs you on any of them stands first, then Starred, then each source's days", async () => {
  const lib = async (id: string, rows: LibraryItem[]): Promise<SourceLibrary> => {
    const { store } = await setup(rows);
    const s = store.getState();
    return {
      source: { id, name: id, host: `${id}.example` },
      signedIn: true,
      reachable: true,
      items: s.items,
      view: s.view,
      counts: s.counts,
      machines: [],
    };
  };
  const at = { updated_at: ROWS_NOW - MIN };
  const libs = [
    await lib("home", [libItem("h1", at), libItem("h2", { ...at, needs_you: true }), libItem("h3", { ...at, starred: true })]),
    await lib("work", [libItem("w1", { updated_at: ROWS_NOW - 24 * 60 * MIN }), libItem("w2", { ...at, needs_you: true })]),
  ];
  const rows = libraryRows(libs, "date", { now: ROWS_NOW, limited: true });
  const said = rows.map((r) => (r.kind === "item" ? r.item.id : r.kind === "day" ? r.title : r.kind === "band" ? r.name : r.kind));
  expect(said).toEqual(["Needs you", "h2", "w2", "starred", "h3", "home", "Today", "h1", "work", "Yesterday", "w1"]);
  expect(new Set(rows.map((r) => r.key)).size).toBe(rows.length);
});
