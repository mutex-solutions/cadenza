// Five newest rows of every session, and every row that needs you: in the web's store and the phone's.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { fakeLibrary, libItem } from "../test/library.ts";
import { hasBoxes } from "./filters.ts";
import { libraryRows } from "./rows.ts";
import { buildSections } from "./sections.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";
import { LibraryStore } from "./store.ts";

const DAY = 24 * 3600_000;
const NOW = 100 * DAY;

const run = (n: number, session_id: string, at: number, extra: Partial<LibraryItem> = {}) =>
  Array.from({ length: n }, (_, i) => libItem(`${session_id}-${i + 1}`, { session_id, updated_at: at - i, ...extra }));

/** Each app's store on one server, with its rows as words: "> <session>", ids and "+<rows Show more brings>". */
const apps = {
  web(server: ReturnType<typeof fakeLibrary>, pageSize: number) {
    const store = new LibraryStore({ client: server.client, pageSize, debounceMs: 10, now: () => NOW });
    const sections = () => {
      const s = store.getState();
      return buildSections(s.items, s.groupBy, {
        counts: s.counts,
        beyond: s.starred,
        view: s.view,
        boxes: hasBoxes(s.filters, s.groupBy),
      });
    };
    return {
      load: () => store.reload(),
      reload: () => store.reload(),
      more: () => store.loadMore(),
      sort: () => void store.sort(),
      note: () => sections()[0]?.note,
      shown: () =>
        sections().flatMap((s) =>
          s.blocks.flatMap((b) => [
            `> ${b.head?.sessionId}`,
            ...[...b.items, ...(b.pins ?? [])].map((i) => i.id),
            ...(b.more ? [`+${b.more}`] : []),
          ]),
        ),
    };
  },
  phone(server: ReturnType<typeof fakeLibrary>, pageSize: number) {
    const source = { id: "home", name: "home", url: "https://home", addedAt: 0 };
    const store = new SourcesLibraryStore({ connections: [{ source, client: server.client }], now: () => NOW, pageSize });
    const rows = () => libraryRows(store.getState().libs, "client", { now: NOW, limited: true });
    return {
      load: () => store.refresh(),
      reload: () => store.reload(),
      more: () => store.loadMore("home"),
      sort: () => store.sort(),
      note: () => rows().flatMap((r) => (r.kind === "group" ? r.detail : []))[0],
      shown: () =>
        rows().flatMap((r) => {
          if (r.kind === "session") return `> ${r.box.slice(2)}`;
          if (r.kind === "item") return r.item.id;
          return r.kind === "more" && r.more ? `+${r.more}` : [];
        }),
    };
  },
};

const setup = (app: keyof typeof apps, rows: LibraryItem[], pageSize = 50, o: { countsSessions?: boolean } = {}) => {
  const server = fakeLibrary(rows, o);
  return { server, ...apps[app](server, pageSize) };
};
const settle = () => vi.runAllTimersAsync();
const both = describe.each(["web", "phone"] as const);

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

both("a session with fresh news, on the %s", (app) => {
  // s1's news is on the page, its older work is below everything of s2.
  const rows = () => [
    ...run(1, "s1", NOW),
    ...run(5, "s2", NOW - 1_000),
    ...run(6, "s0", NOW - DAY).map((r) => ({ ...r, session_id: "s1" })),
  ];
  const five = ["> s1", "s1-1", "s0-1", "s0-2", "s0-3", "s0-4", "+2", "> s2", "s2-1", "s2-2", "s2-3", "s2-4", "s2-5"];

  it("shows its five newest, also those below the page, and keeps them", async () => {
    const t = setup(app, rows(), 6);
    await t.load();
    await settle();
    expect(t.shown()).toEqual(five);
    await t.reload();
    await settle();
    expect(t.shown()).toEqual(five);
  });

  it("isn't asked about again while nothing in it changed", async () => {
    const t = setup(app, rows(), 6);
    await t.load();
    await settle();
    t.server.asked.length = 0;
    await t.reload();
    await settle();
    expect(t.server.asked.filter((q) => q.session)).toEqual([]);
    t.server.drop("s0-2");
    await t.reload();
    await settle();
    expect(t.shown().slice(0, 7)).toEqual(["> s1", "s1-1", "s0-1", "s0-3", "s0-4", "s0-5", "+1"]);
  });

  it("gets its rows after the next answer when they couldn't be fetched, without an error", async () => {
    const t = setup(app, rows(), 6);
    const { call } = t.server.client;
    t.server.client.call = ((name: string, o?: { query?: { session?: string } }) =>
      o?.query?.session ? Promise.reject(new ApiError("internal", "Broken", 500)) : call(name as never, o as never)) as never;
    await t.load();
    await settle();
    expect(t.shown().slice(0, 3)).toEqual(["> s1", "s1-1", "+5"]);
    t.server.client.call = call;
    await t.reload();
    await settle();
    expect(t.shown()).toEqual(five);
  });

  it("shows its five also when it comes with the next page, or in a new order", async () => {
    const t = setup(
      app,
      [
        ...run(6, "s2", NOW),
        ...rows().map((r) => ({
          ...r,
          updated_at: r.updated_at - 10_000,
          id: r.id.replace("s2", "s3"),
          session_id: r.session_id === "s2" ? "s3" : "s1",
        })),
      ],
      6,
    );
    await t.load();
    await t.more();
    await settle();
    expect(t.shown()).toContain("s0-4");
    t.sort();
    await settle();
    expect(t.shown()).toContain("s0-4");
  });

  it("shows what is loaded with a server that doesn't count sessions", async () => {
    const t = setup(app, rows(), 6, { countsSessions: false });
    await t.load();
    await settle();
    expect(t.shown().slice(0, 3)).toEqual(["> s1", "s1-1", "> s2"]);
    expect(t.server.asked.every((q) => !q.session)).toBe(true);
  });
});

both("a row that needs you, on the %s", (app) => {
  const asks = { needs_you: true };

  it("shows below the five newest, and Show more counts the others", async () => {
    const rows = run(8, "s1", NOW);
    rows[6] = { ...rows[6]!, ...asks };
    const t = setup(app, rows);
    await t.load();
    const five = ["> s1", "s1-1", "s1-2", "s1-3", "s1-4", "s1-5"];
    expect(t.shown()).toEqual([...five, "s1-7", "+2"]);
    // Answered, it stays where it is until the order is made new.
    t.server.put("s1-7", { needs_you: false });
    await t.reload();
    expect(t.shown()).toEqual([...five, "s1-7", "+2"]);
    t.sort();
    expect(t.shown()).toEqual([...five, "+3"]);
  });

  it("leaves no Show more when it was the only one behind it", async () => {
    const rows = run(6, "s1", NOW);
    rows[5] = { ...rows[5]!, ...asks };
    const t = setup(app, rows);
    await t.load();
    expect(t.shown()).toEqual(["> s1", "s1-1", "s1-2", "s1-3", "s1-4", "s1-5", "s1-6"]);
  });

  it("shows also when it lies below the loaded page", async () => {
    const rows = run(12, "s1", NOW);
    rows[10] = { ...rows[10]!, ...asks };
    const t = setup(app, [...rows, ...run(3, "s2", NOW - DAY, asks)], 6);
    await t.load();
    await settle();
    // s2 as a whole is further down: its rows come with it.
    expect(t.shown()).toEqual(["> s1", "s1-1", "s1-2", "s1-3", "s1-4", "s1-5", "s1-11", "+5"]);
    t.server.put("s1-11", { needs_you: false });
    await t.reload();
    await settle();
    expect(t.shown()).toEqual(["> s1", "s1-1", "s1-2", "s1-3", "s1-4", "s1-5", "+5"]);
  });
});

it.each(["web", "phone"] as const)("says how many sessions a computer has only once the whole library is here, on the %s", async (app) => {
  const t = setup(app, [...run(2, "s1", NOW), ...run(2, "s2", NOW - 10)], 2);
  await t.load();
  expect(t.note()).toBe(app === "web" ? "" : "offline");
  await t.more();
  expect(t.note()).toBe(app === "web" ? "2 sessions" : "offline · 2 sessions");
});
