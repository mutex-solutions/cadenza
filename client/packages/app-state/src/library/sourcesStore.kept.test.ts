import { describe, expect, it } from "vitest";
import type { LibraryCounts, LibraryItem, LibraryPage, Machine } from "@cadenza/app-transport/api";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { Source } from "../sources/sources.ts";
import { libItem } from "../test/library.ts";
import { EMPTY_FILTER } from "./sourceFilter.ts";
import { SourcesLibraryStore, type KeptLibraries, type KeptLibrary } from "./sourcesStore.ts";

const NOW = 100 * 60_000;
const OFFLINE = new ApiError("offline", "Can't reach", 0);
const src = (id: string): Source => ({ id, name: id, url: `https://${id}`, addedAt: 0 });
const page = (items: LibraryItem[]): LibraryPage => ({ items, as_of: 1 });

/** A client that answers the library with answer, or fails with it. */
function client(answer: LibraryPage | Error): Client {
  const call = async (name: string) => {
    if (answer instanceof Error) throw answer;
    return name === "library" ? answer : { machines: [] };
  };
  return { baseUrl: "", call, url: () => "", authHeaders: () => ({}) } as unknown as Client;
}

function keptIn(saved: Record<string, KeptLibrary> = {}): KeptLibraries & { saved: Record<string, KeptLibrary> } {
  return {
    saved,
    load: async (id) => saved[id],
    save: async (id, lib) => {
      saved[id] = lib;
    },
  };
}

const store = (c: Client, kept: KeptLibraries) =>
  new SourcesLibraryStore({ connections: [{ source: src("home"), client: c }], now: () => NOW, kept });

describe("the library kept for a start without the server", () => {
  it("keeps the unfiltered library each time it loads", async () => {
    const kept = keptIn();
    const s = store(client(page([libItem("a1"), libItem("a2")])), kept);
    await s.setFilter(EMPTY_FILTER);
    expect(kept.saved.home).toMatchObject({ at: NOW, machines: [] });
    expect(kept.saved.home?.items.map((i) => i.id)).toEqual(["a1", "a2"]);
  });

  it("keeps nothing of a filtered view, so a search never replaces the library", async () => {
    const kept = keptIn();
    const s = store(client(page([libItem("a1")])), kept);
    await s.setFilter({ ...EMPTY_FILTER, q: "plan" });
    expect(kept.saved).toEqual({});
  });

  it("shows the kept rows as saved when the server can't be reached on a fresh start", async () => {
    const kept = keptIn({ home: { items: [libItem("a1")], machines: [], at: NOW - 3 * 3600_000 } });
    const s = store(client(OFFLINE), kept);
    await s.setFilter(EMPTY_FILTER);
    const lib = s.getState().libs[0];
    expect(lib?.items.map((i) => i.id)).toEqual(["a1"]);
    expect({ signedIn: lib?.signedIn, reachable: lib?.reachable, staleFor: lib?.staleFor }).toEqual({
      signedIn: true,
      reachable: false,
      staleFor: "3 h",
    });
    expect(s.getState().error).toBeNull();
  });

  it("shows the kept rows at once and replaces them when the server answers", async () => {
    const kept = keptIn({ home: { items: [libItem("old")], machines: [], at: NOW - 60_000 } });
    const s = store(client(page([libItem("new")])), kept);
    const seen: string[][] = [];
    s.subscribe(() => {
      const ids = s.getState().libs[0]?.items.map((i) => i.id);
      if (ids && String(seen[seen.length - 1]) !== String(ids)) seen.push(ids);
    });
    await s.setFilter(EMPTY_FILTER);
    expect(seen).toEqual([["old"], ["new"]]);
    expect(s.getState().libs[0]?.reachable).toBe(true);
  });

  it("shows the kept rows as saved, with the error, when the server answers with an error", async () => {
    const kept = keptIn({ home: { items: [libItem("a1")], machines: [], at: NOW - 3 * 3600_000 } });
    const s = store(client(new ApiError("internal", "Something went wrong", 500)), kept);
    await s.setFilter(EMPTY_FILTER);
    const lib = s.getState().libs[0];
    expect(lib?.items.map((i) => i.id)).toEqual(["a1"]);
    expect({ reachable: lib?.reachable, staleFor: lib?.staleFor }).toEqual({ reachable: false, staleFor: "3 h" });
    expect(s.getState().error).toBe("Something went wrong");
    expect(kept.saved.home?.at).toBe(NOW - 3 * 3600_000);
  });

  it("shows nothing kept, counts and machines too, once the server says the sign-in is over", async () => {
    const machine = { id: "m1", name: "laptop", last_seen_at: NOW } as Machine;
    const counts = { all: 1 } as unknown as LibraryCounts;
    const kept = keptIn({ home: { items: [libItem("a1")], counts, machines: [machine], at: NOW - 60_000 } });
    const s = store(client(new ApiError("unauthorized", "Log in", 401)), kept);
    await s.setFilter(EMPTY_FILTER);
    const lib = s.getState().libs[0];
    expect(lib).toMatchObject({ signedIn: false, items: [], machines: [] });
    expect(lib?.counts).toBeUndefined();
  });

  it("does not show kept rows for a filtered view", async () => {
    const kept = keptIn({ home: { items: [libItem("a1")], machines: [], at: NOW } });
    const s = store(client(OFFLINE), kept);
    await s.setFilter({ ...EMPTY_FILTER, need: true });
    expect(s.getState().libs[0]?.items ?? []).toEqual([]);
  });

  describe("when the server goes away after the library loaded", () => {
    const counts = { total: 26, matching: 26, needs_you: 1 } as unknown as LibraryCounts;
    const all = [libItem("a1", { needs_you: true }), libItem("a2", { title: "Refunds" }), libItem("a3")];

    /** A server that answers the whole library or, for a search, its second row; it goes away with down(). */
    function setup() {
      let up = true;
      const call = async (name: string, o?: { query?: { q?: string } }) => {
        if (!up) throw OFFLINE;
        if (name !== "library") return { machines: [] };
        return o?.query?.q ? { ...page([all[1]!]), counts: { ...counts, matching: 1 } } : { ...page(all), counts };
      };
      const c = { baseUrl: "", call, url: () => "", authHeaders: () => ({}) } as unknown as Client;
      return { s: store(c, keptIn()), down: () => (up = false) };
    }
    const shown = (s: SourcesLibraryStore) => {
      const lib = s.getState().libs[0];
      return { ids: lib?.items.map((i) => i.id), matching: lib?.counts?.matching, total: lib?.counts?.total, reachable: lib?.reachable };
    };

    it("filters the saved library, with its own count", async () => {
      const { s, down } = setup();
      await s.setFilter(EMPTY_FILTER);
      down();
      await s.setFilter({ ...EMPTY_FILTER, need: true });
      expect(shown(s)).toEqual({ ids: ["a1"], matching: 1, total: 26, reachable: false });
    });

    it("shows the whole saved library again once the search is cleared", async () => {
      const { s, down } = setup();
      await s.setFilter(EMPTY_FILTER);
      await s.setFilter({ ...EMPTY_FILTER, q: "refunds" });
      down();
      await s.reload("home");
      expect(shown(s)).toEqual({ ids: ["a2"], matching: 1, total: 26, reachable: false });
      await s.setFilter(EMPTY_FILTER);
      expect(shown(s)).toEqual({ ids: ["a1", "a2", "a3"], matching: 26, total: 26, reachable: false });
    });
  });

  it("an artifact opened offline stays read through a filter and the next start", async () => {
    const kept = keptIn({ home: { items: [libItem("a1", { unread: true }), libItem("a2", { unread: true })], machines: [], at: NOW } });
    const s = store(client(OFFLINE), kept);
    await s.setFilter(EMPTY_FILTER);
    s.markSeen("home", "a1");
    const unread = (x: SourcesLibraryStore) =>
      x
        .getState()
        .libs[0]?.items.filter((i) => i.unread)
        .map((i) => i.id);
    expect(unread(s)).toEqual(["a2"]);
    await s.setFilter({ ...EMPTY_FILTER, q: "a" });
    await s.setFilter(EMPTY_FILTER);
    expect(unread(s)).toEqual(["a2"]);
    const next = store(client(OFFLINE), kept);
    await next.setFilter(EMPTY_FILTER);
    expect(unread(next)).toEqual(["a2"]);
  });

  it("calls no computer online while the source can't be reached, only when each was seen", async () => {
    const machine = { id: "m1", name: "laptop", last_seen_at: NOW - 60_000 } as Machine;
    const s = store(client(OFFLINE), keptIn({ home: { items: [libItem("a1")], machines: [machine], at: NOW } }));
    await s.setFilter(EMPTY_FILTER);
    expect(s.getState().libs[0]?.machines).toEqual([{ id: "m1", name: "laptop", online: false, seenAgo: "1 min" }]);
  });

  it("a kept copy that can't be read is the same as none", async () => {
    const kept: KeptLibraries = { load: () => Promise.reject(new Error("disk")), save: () => Promise.reject(new Error("disk")) };
    const s = store(client(page([libItem("a1")])), kept);
    await s.setFilter(EMPTY_FILTER);
    expect(s.getState().libs[0]?.items.map((i) => i.id)).toEqual(["a1"]);
  });
});
