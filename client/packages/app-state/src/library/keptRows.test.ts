import { describe, expect, it } from "vitest";
import { createClient } from "@cadenza/app-transport";
import { fakeFetch, libraryItem as item } from "@cadenza/app-transport/test/fakes";
import { NO_FILTERS } from "./filters.ts";
import type { KeptRows } from "./keptRows.ts";
import { LibraryStore } from "./store.ts";

const counts = { total: 2, matching: 2, needs_you: 0, starred: 0, clients: [], agents: ["codex"], authors: [] };
const page = (...ids: string[]) => ({ body: { items: ids.map((id) => item(id)), counts, as_of: 1 } });

/** A store with rows kept before, and a server that is away, fails, or answers. */
function setup(kept?: KeptRows, load?: () => Promise<KeptRows | undefined>) {
  const at: { answer: "away" | { status?: number; body: unknown }; kept: KeptRows | undefined } = { answer: "away", kept };
  const f = fakeFetch({ "GET /api/v1/library": () => (at.answer === "away" ? { body: {} } : at.answer) });
  const fetch = ((input, init) =>
    at.answer === "away" ? Promise.reject(new TypeError("away")) : f.fetch(input, init)) as typeof globalThis.fetch;
  const store = new LibraryStore({
    client: createClient({ fetch }),
    kept: { load: load ?? (async () => at.kept), keeping: () => (rows) => void (at.kept = rows) },
  });
  return { at, store, ids: () => store.getState().items.map((i) => i.id) };
}

describe("the rows kept by an earlier visit", () => {
  it("show while away, then drop missing rows and keep new ones behind Show", async () => {
    const t = setup({ items: [item("a"), item("b")], starred: [], counts });
    await t.store.reload();
    expect(t.ids()).toEqual(["a", "b"]);
    expect(t.store.getState()).toMatchObject({ ready: true, counts, error: { offline: true } });
    t.at.answer = page("c", "a");
    await t.store.reload();
    expect(t.ids()).toEqual(["a"]);
    expect(t.store.getState().view.waiting.map((i) => i.id)).toEqual(["c"]);
    t.store.sort();
    expect(t.ids()).toEqual(["c", "a"]);
    expect(t.store.getState().error).toBeUndefined();
  });

  it("keep their order on reconnect", async () => {
    const t = setup({ items: [item("a"), item("b")], starred: [], counts });
    await t.store.reload();
    t.at.answer = page("b", "a");
    await t.store.reload();
    expect(t.ids()).toEqual(["a", "b"]);
  });

  it("show new work directly when the saved list was empty", async () => {
    const t = setup({ items: [], starred: [] });
    await t.store.reload();
    t.at.answer = page("a");
    await t.store.reload();
    expect(t.ids()).toEqual(["a"]);
  });

  it("count only saved rows, including each star once, until the live answer", async () => {
    const star = item("a", { starred: true, needs_you: true });
    const group = { key: "m:m1", name: "Work", total: 207, matching: 207, needs_you: 5 };
    const t = setup({
      items: [star, item("b")],
      starred: [star, item("c", { starred: true })],
      counts: { ...counts, total: 207, matching: 207, starred: 10, needs_you: 5, clients: [group] },
    });
    await t.store.reload();
    expect(t.store.getState().counts).toMatchObject({
      total: 3,
      matching: 3,
      starred: 2,
      needs_you: 1,
      clients: [{ ...group, total: 3, matching: 3, needs_you: 1 }],
    });
    expect(t.store.getState().next).toBeUndefined();
    t.at.answer = page("b", "a");
    await t.store.reload();
    expect(t.store.getState().counts).toEqual(counts);
  });

  it("keep loaded pages up to 200 rows", async () => {
    const t = setup();
    t.at.answer = { body: { ...page("a").body, next: "cursor" } };
    await t.store.reload();
    const more = Array.from({ length: 200 }, (_, i) => String(i));
    t.at.answer = page(...more);
    await t.store.loadMore();
    expect(t.ids()).toHaveLength(201);
    expect(t.at.kept?.items).toHaveLength(200);
    expect(t.at.kept?.items.at(-1)?.id).toBe("198");
  });

  it("do not return after the last row is removed and the next read fails", async () => {
    const t = setup();
    t.at.answer = page("a");
    await t.store.reload();
    t.store.removed("a");
    t.at.answer = "away";
    await t.store.reload();
    expect(t.ids()).toEqual([]);
    expect(t.at.kept?.items).toEqual([]);
  });

  it("discard a page already on its way when a row on it is removed", async () => {
    const t = setup();
    t.at.answer = { body: { ...page("a").body, next: "cursor" } };
    await t.store.reload();
    t.at.answer = page("b");
    const pending = t.store.loadMore();
    t.store.removed("b");
    await pending;
    expect(t.at.kept?.items.map((i) => i.id)).toEqual(["a"]);
    expect(t.ids()).toEqual(["a"]);
    t.store.stop();
  });

  it("never read stale storage into a settled empty list", async () => {
    const t = setup(undefined, async () => ({ items: [item("old")], starred: [] }));
    t.at.answer = page();
    await t.store.reload();
    t.at.answer = "away";
    await t.store.reload();
    expect(t.ids()).toEqual([]);
  });

  it("evict a star below the saved pages even when opened under a filter", async () => {
    const t = setup({ items: [item("b")], starred: [item("a", { starred: true })] });
    t.at.answer = page("a");
    t.store.setFilters({ ...NO_FILTERS, star: true });
    await t.store.reload();
    t.store.removed("a");
    t.at.answer = "away";
    await t.store.reload();
    expect(t.at.kept?.starred).toEqual([]);
    expect(t.at.kept?.items.map((i) => i.id)).toEqual(["b"]);
  });

  it("forget a removal even under a filter, without losing other rows", async () => {
    const t = setup();
    t.at.answer = page("a", "b");
    await t.store.reload();
    t.at.answer = page("a");
    t.store.setFilters({ ...NO_FILTERS, need: true });
    await t.store.reload();
    t.store.removed("a");
    t.at.answer = "away";
    await t.store.reload();
    const next = setup(t.at.kept);
    await next.store.reload();
    expect(next.ids()).toEqual(["b"]);
  });

  it("ignore a storage read that finishes after sign-out", async () => {
    let start!: () => void;
    let release!: (rows: KeptRows) => void;
    const started = new Promise<void>((done) => (start = done));
    const rows = new Promise<KeptRows>((done) => (release = done));
    const t = setup(undefined, () => {
      start();
      return rows;
    });
    const pending = t.store.reload();
    await started;
    t.store.stop();
    release({ items: [item("a")], starred: [] });
    await pending;
    expect(t.ids()).toEqual([]);
    expect(t.store.getState().ready).toBe(false);
  });

  it("stay away when the server answers with an error", async () => {
    const t = setup({ items: [item("a")], starred: [] });
    t.at.answer = { status: 500, body: { error: { kind: "internal", message: "boom" } } };
    await t.store.reload();
    expect(t.ids()).toEqual([]);
  });

  it("stay away under a search", async () => {
    const t = setup({ items: [item("a")], starred: [] });
    t.store.setFilters({ ...NO_FILTERS, q: "plan" });
    await t.store.reload();
    expect(t.ids()).toEqual([]);
  });

  it("stay away under a filter and after a sign-out", async () => {
    const t = setup({ items: [item("a")], starred: [] });
    t.store.setFilters({ ...NO_FILTERS, need: true });
    await t.store.reload();
    expect(t.ids()).toEqual([]);
    t.store.setFilters(NO_FILTERS);
    const load = t.store.reload();
    t.store.stop();
    await load;
    expect(t.ids()).toEqual([]);
  });

  it("are the whole library's last answer, not a filter's", async () => {
    const t = setup();
    t.at.answer = page("a", "b");
    await t.store.reload();
    expect(t.at.kept?.items.map((i) => i.id)).toEqual(["a", "b"]);
    t.at.answer = page("b");
    t.store.setFilters({ ...NO_FILTERS, need: true });
    await t.store.reload();
    expect(t.at.kept?.items.map((i) => i.id)).toEqual(["a", "b"]);
  });
});
