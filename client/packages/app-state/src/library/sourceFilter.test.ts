import { describe, expect, it } from "vitest";
import {
  EMPTY_FILTER,
  sourceEmptyText,
  filterCount,
  sourceFilterTags,
  isFiltering,
  pick,
  removeSourceTag,
  resultLine,
  toLibraryQuery,
  type LibraryFilter,
} from "./sourceFilter.ts";

const names = { source: (id: string) => (id === "home" ? "Home" : id), machine: (_s: string, m: string) => m };
const f = (over: Partial<LibraryFilter>): LibraryFilter => ({ ...EMPTY_FILTER, ...over });

describe("counts", () => {
  it.each<[Partial<LibraryFilter>, number, boolean]>([
    [{}, 0, false],
    [{ q: "  " }, 0, false],
    [{ q: "x" }, 0, true],
    [{ need: true }, 0, true],
    [{ star: true }, 0, true],
    [{ who: "agents" }, 1, true],
    [{ where: { source: "home" }, also: ["public", "approved"] }, 3, true],
    [{ agent: "codex" }, 1, true],
  ])("%o → %d", (over, count, filtering) => {
    expect(filterCount(f(over))).toBe(count);
    expect(isFiltering(f(over))).toBe(filtering);
  });
});

describe("toLibraryQuery", () => {
  it("cuts a pasted text to what a server takes", () => {
    expect(toLibraryQuery({ ...EMPTY_FILTER, q: "🚀".repeat(10_000) }, "home")).toEqual({ q: "🚀".repeat(256) });
  });
  it.each<[Partial<LibraryFilter>, string, object | null]>([
    [{}, "home", {}],
    [{ q: " check ", need: true, star: true }, "home", { q: "check", need: true, star: true }],
    [{ who: "shared", also: ["public", "readable"] }, "home", { who: "shared", also: "public,readable" }],
    [{ where: { source: "home", machine: "m1" } }, "home", { machine: "m1" }],
    [{ where: { source: "home" } }, "home", {}],
    [{ agent: "codex", also: ["only_you"] }, "home", { agent: "codex", also: "only_you" }],
    [{ where: { source: "home" } }, "mutex", null],
  ])("%o on %s", (over, src, want) => {
    expect(toLibraryQuery(f(over), src)).toEqual(want);
  });
});

describe("pick", () => {
  it.each<[Partial<LibraryFilter>, "who" | "agent" | "where" | "also", string, Partial<LibraryFilter>]>([
    [{}, "who", "agents", { who: "agents" }],
    [{}, "who", "nonsense", { who: "all" }],
    [{ where: { source: "home", machine: "vm0" } }, "who", "yours", { who: "yours", where: { source: "home" } }],
    [{ where: { source: "home", machine: "vm0" } }, "who", "agents", { who: "agents", where: { source: "home", machine: "vm0" } }],
    [{}, "where", "src:mutex", { where: { source: "mutex" } }],
    [{}, "where", "m:home:vm0", { where: { source: "home", machine: "vm0" } }],
    [{}, "where", "m:10.0.2.2:18480:m_vm0", { where: { source: "10.0.2.2:18480", machine: "m_vm0" } }],
    [{}, "where", "src:10.0.2.2:18480", { where: { source: "10.0.2.2:18480" } }],
    [{ where: { source: "home" } }, "where", "all", { where: null }],
    [{}, "also", "public", { also: ["public"] }],
    [{ also: ["public"] }, "also", "public", { also: [] }],
    [{ also: ["public"] }, "also", "bogus", { also: ["public"] }],
    [{ who: "yours" }, "agent", "codex", { agent: "codex" }],
    [{ agent: "codex" }, "who", "agents", { who: "agents" }],
    [{ agent: "codex", also: ["public", "approved"] }, "also", "only_you", { agent: "codex", also: ["approved", "only_you"] }],
    [{ who: "shared", also: ["readable"] }, "also", "only_you", { also: ["only_you"] }],
    [{ also: ["only_you"] }, "also", "readable", { also: ["readable"] }],
    [{ also: ["only_you"] }, "also", "approved", { also: ["only_you", "approved"] }],
    [{ also: ["only_you", "archived"] }, "who", "shared", { who: "shared", also: ["archived"] }],
  ])("%o + %s=%s", (over, key, value, want) => {
    expect(pick(f(over), key, value)).toEqual(f(want));
  });
});

describe("tags", () => {
  const all = f({ star: true, need: true, who: "shared", where: { source: "home", machine: "vm0" }, also: ["readable"] });
  it("lists every active filter in order", () => {
    expect(sourceFilterTags(all, names)).toEqual([
      { key: "star", label: "Starred" },
      { key: "need", label: "Needs you" },
      { key: "who", label: "Shared with you" },
      { key: "where", label: "vm0" },
      { key: "also:readable", label: "Agents can read" },
    ]);
    expect(sourceFilterTags(f({ where: { source: "home" } }), names)).toEqual([{ key: "where", label: "Home" }]);
  });
  it("names one agent under Who, and removes it", () => {
    const one = f({ agent: "opencode", also: ["approved", "only_you"] });
    expect(sourceFilterTags(one, names).map((t) => t.label)).toEqual(["OpenCode", "Only you", "Approved"]);
    expect(removeSourceTag(one, "who").agent).toBe("");
  });
  it("removes each one", () => {
    let g = all;
    for (const t of sourceFilterTags(all, names)) g = removeSourceTag(g, t.key);
    expect(g).toEqual(EMPTY_FILTER);
    expect(removeSourceTag(all, "nope")).toBe(all);
  });
});

describe("result line and empty text", () => {
  it.each<[Partial<LibraryFilter>, string | null]>([
    [{}, null],
    [{ need: true }, "2 of 12"],
    [{ q: "check" }, "2 of 12 match “check”"],
  ])("%o → %s", (over, want) => {
    expect(resultLine(f(over), 2, 12)).toBe(want);
  });
  it.each<[Partial<LibraryFilter>, string]>([
    [{ agent: "codex" }, "Nothing from Codex"],
    [{ agent: "my-bot" }, "Nothing from my-bot"],
    [{ where: { source: "home" } }, "Nothing from Home"],
    [{ where: { source: "home", machine: "vm0" } }, "Nothing from vm0"],
    [{ agent: "codex", where: { source: "home" } }, "Nothing found"],
    [{ agent: "codex", need: true }, "Nothing found"],
    [{ where: { source: "home" }, star: true }, "Nothing found"],
    [{ who: "shared" }, "Nothing found"],
    [{ also: ["public"] }, "Nothing found"],
  ])("%o → %s", (over, want) => {
    expect(sourceEmptyText(f(over), names)).toBe(want);
  });
});
