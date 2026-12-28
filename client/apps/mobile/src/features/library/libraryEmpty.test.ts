import { describe, expect, it } from "vitest";
import { EMPTY_FILTER, libraryRows, type SourceLibrary } from "@cadenza/app-state";
import { libItem } from "@cadenza/app-state/test/library";
import { emptyMessage, listedRows, nothingNeedsYou, signedOutOfAll } from "./libraryEmpty";

const names = { source: (id: string) => id, machine: (_s: string, m: string) => m };
const lib = (over: Partial<SourceLibrary> = {}): SourceLibrary => ({
  source: { id: "home", name: "Home", host: "home.lan", mode: "Local" },
  signedIn: true,
  reachable: true,
  items: [],
  machines: [],
  ...over,
});

describe("emptyMessage", () => {
  it("says only that the source can't be reached when it is offline (never 'nothing here' too)", () => {
    const m = emptyMessage([lib({ reachable: false })], EMPTY_FILTER, names);
    expect(m).toMatchObject({ title: "Can't reach Home.", tone: "offline" });
    expect(m.title + (m.body ?? "")).not.toMatch(/Nothing/);
  });
  it("names no single source when several are offline", () => {
    expect(emptyMessage([lib({ reachable: false }), lib({ reachable: false })], EMPTY_FILTER, names).title).toBe(
      "Can't reach your sources.",
    );
  });
  it("is the empty library otherwise", () => {
    expect(emptyMessage([lib()], EMPTY_FILTER, names)).toEqual({
      title: "Nothing here yet.",
      body: "Agents add artifacts with cadenza post.",
    });
  });
  it("says what the search missed and what search looks at", () => {
    expect(emptyMessage([lib()], { ...EMPTY_FILTER, q: "checkout" }, names)).toEqual({
      title: "Nothing matches “checkout”.",
      body: "Every word has to match. Try fewer words, or only the start of one.",
    });
  });
  it("says what the filter left out", () => {
    const says = (f: Partial<typeof EMPTY_FILTER>) => emptyMessage([lib()], { ...EMPTY_FILTER, ...f }, names);
    const body = "Try another filter.";
    expect(says({ agent: "codex" })).toEqual({ title: "Nothing from Codex.", body });
    expect(says({ where: { source: "Home" } })).toEqual({ title: "Nothing from Home.", body });
    expect(says({ agent: "codex", star: true })).toEqual({ title: "Nothing found.", body });
    expect(says({ who: "shared" })).toEqual({ title: "Nothing found.", body });
  });
});

describe("signedOutOfAll", () => {
  const out = lib({ signedIn: false });
  it("names every source when none is signed in", () => {
    expect(signedOutOfAll([out, out], 2)).toEqual([out.source, out.source]);
  });
  it("is nothing with one signed in, reachable or not, one still to load, or no source", () => {
    expect(signedOutOfAll([out, lib()], 2)).toEqual([]);
    expect(signedOutOfAll([out, lib({ reachable: false })], 2)).toEqual([]);
    expect(signedOutOfAll([out], 2)).toEqual([]);
    expect(signedOutOfAll([], 0)).toEqual([]);
  });
});

describe("listedRows", () => {
  const two = [lib(), lib({ source: { id: "work", name: "Work", host: "work.lan", mode: "Public" } })];
  it("drops the empty source bands when a search matches nothing", () => {
    const rows = libraryRows(two, "none", { now: 0 });
    expect(rows.map((r) => r.kind)).toEqual(["band", "band"]);
    expect(listedRows(rows, { ...EMPTY_FILTER, q: "zzzqq" })).toEqual([]);
  });
  it("keeps the bands where a server is too old for the filter, to say so there", () => {
    const rows = libraryRows([lib(), lib({ older: true })], "none", { now: 0 });
    expect(rows.map((r) => r.kind)).toEqual(["band", "band", "newer"]);
    expect(listedRows(rows, { ...EMPTY_FILTER, agent: "codex" })).toBe(rows);
  });
  it("keeps the bands with the rows a search found, and when nothing is filtered", () => {
    const found = libraryRows([lib({ items: [libItem("a1")] }), two[1] as SourceLibrary], "none", { now: 0 });
    expect(listedRows(found, { ...EMPTY_FILTER, q: "a" })).toBe(found);
    const empty = libraryRows(two, "none", { now: 0 });
    expect(listedRows(empty, EMPTY_FILTER)).toBe(empty);
  });
});

describe("nothingNeedsYou", () => {
  const need = { ...EMPTY_FILTER, need: true };
  const counted = (needs_you: number) =>
    lib({ counts: { total: 4, matching: 0, needs_you, starred: 0, clients: [], agents: [], authors: [] } });
  it("is said once nothing waits on any source", () => {
    expect(nothingNeedsYou([counted(0), counted(0)], need)).toBe(true);
    expect(nothingNeedsYou([counted(0), counted(1)], need)).toBe(false);
  });
  it("is not said without Needs you, or when a source can't tell", () => {
    expect(nothingNeedsYou([counted(0)], EMPTY_FILTER)).toBe(false);
    expect(nothingNeedsYou([{ ...counted(0), reachable: false }], need)).toBe(false);
    expect(nothingNeedsYou([lib()], need)).toBe(false);
    expect(nothingNeedsYou([lib({ signedIn: false })], need)).toBe(false);
  });
});
