// A server that doesn't know the filter: one agent, and Only you.
import { describe, expect, it } from "vitest";
import { fakeLibrary, libItem } from "../test/library.ts";
import type { Source } from "../sources/sources.ts";
import { NO_FILTERS } from "./filters.ts";
import { libraryRows } from "./rows.ts";
import { EMPTY_FILTER } from "./sourceFilter.ts";
import { SourcesLibraryStore } from "./sourcesStore.ts";
import { LibraryStore } from "./store.ts";

const src = (id: string): Source => ({ id, name: id, url: `https://${id}`, addedAt: 0 });
const rows = () => [libItem("plan", { agent: "codex" }), libItem("note", { agent: "gemini" })];
const asksNew = (q: { agent?: string; also?: string }) => !!q.agent || !!q.also?.includes("only_you");

describe("on the phone, with several servers", () => {
  it("keeps the older one's heading and says why it shows nothing, and brings its rows once it is updated", async () => {
    const [home, work] = [fakeLibrary(rows()), fakeLibrary([libItem("w1", { agent: "codex" })], { older: true })];
    const s = new SourcesLibraryStore({
      connections: [
        { source: src("home"), client: home.client },
        { source: src("work"), client: work.client },
      ],
      now: () => 2_000,
    });
    await s.setFilter(EMPTY_FILTER);
    await s.setFilter({ ...EMPTY_FILTER, agent: "codex" });
    const list = () => libraryRows(s.getState().libs, "date", { now: 2_000 }).map((r) => (r.kind === "item" ? r.item.id : r.key));
    expect(list()).toEqual(["band/home", "plan", "band/work", "newer/work"]);
    expect(work.asked.some(asksNew)).toBe(false);
    expect(s.getState().libs[1]?.counts).toMatchObject({ total: 1, matching: 0 });

    work.older = false;
    await s.reload("work");
    expect(list()).toEqual(["band/home", "plan", "band/work", "w1"]);

    work.older = true;
    await s.setFilter(EMPTY_FILTER);
    expect(list()).toEqual(["band/home", "plan", "note", "band/work", "w1"]);
  });
});

describe("on the web, one store for each server", () => {
  it("shows no rows of an older one, and all of them without the filter", async () => {
    const work = fakeLibrary(rows(), { older: true });
    const store = new LibraryStore({ client: work.client });
    const answered = () =>
      new Promise<void>((done) => {
        const stop = store.subscribe((s) => s.loading || (stop(), done()));
      });
    await store.reload();
    store.setFilters({ ...NO_FILTERS, also: ["only_you"] });
    await answered();
    expect(store.getState()).toMatchObject({ older: true, items: [], ready: true, counts: { total: 2, matching: 0 } });
    expect(store.getState().error).toBeUndefined();
    expect(work.asked.some(asksNew)).toBe(false);
    store.setFilters(NO_FILTERS);
    await answered();
    expect(store.getState().older).toBeUndefined();
    expect(store.getState().items).toHaveLength(2);
  });
});
