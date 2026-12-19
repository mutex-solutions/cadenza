import { describe, expect, it } from "vitest";
import type { LibraryCounts } from "@cadenza/app-transport/api";
import { libraryItem as item } from "@cadenza/app-transport/test/fakes";
import { NO_FILTERS, isFiltered, menuFilterCount, toQuery, toggleAlso } from "./filters.ts";
import { buildSections, rowOrder } from "./sections.ts";
import { emptyText, filterTags, removeTag, resultCount, rowFlag, rowLabel, rowWhat, shortAgo, spokenAgo, tabTitle } from "./wording.ts";

const counts = (extra: Partial<LibraryCounts> = {}): LibraryCounts => ({
  total: 12,
  matching: 2,
  needs_you: 1,
  starred: 0,
  machines: [
    { key: "yours", total: 1, matching: 1, needs_you: 0 },
    { key: "m:m1", name: "vm0", total: 3, matching: 3, needs_you: 1 },
    { key: "m:m2", name: "macbook", total: 1, matching: 1, needs_you: 0 },
  ],
  authors: [],
  ...extra,
});

describe("filters", () => {
  it("sends only what is set", () => {
    expect(toQuery(NO_FILTERS)).toEqual({});
    const f = {
      ...NO_FILTERS,
      q: "  check ",
      need: true,
      star: true,
      who: "agents" as const,
      machine: "m1",
      also: toggleAlso(toggleAlso(NO_FILTERS, "readable"), "approved").also,
    };
    expect(toQuery(f, "c1", 50)).toEqual({
      cursor: "c1",
      limit: 50,
      q: "check",
      need: true,
      star: true,
      who: "agents",
      machine: "m1",
      also: "approved,readable",
    });
  });

  it("counts menu filters and knows when anything narrows the list", () => {
    expect(isFiltered(NO_FILTERS)).toBe(false);
    expect(isFiltered({ ...NO_FILTERS, q: " " })).toBe(false);
    expect(isFiltered({ ...NO_FILTERS, need: true })).toBe(true);
    expect(menuFilterCount({ ...NO_FILTERS, who: "yours", machine: "m1", also: ["public"] })).toBe(3);
    expect(toggleAlso({ ...NO_FILTERS, also: ["public"] }, "public").also).toEqual([]);
  });
});

describe("sections", () => {
  const items = [
    item("a", { starred: true }),
    item("b", { session_id: "s2", agent: "claude-code", repo: "cadenza" }),
    item("c"),
    item("d", { author: "yours", session_id: undefined, groups: { machine: "yours", author: "yours" } }),
    item("e", { machine: "macbook", machine_id: "m2", groups: { machine: "m:m2", author: "agents" } }),
  ];

  it("puts Starred first, then the machine groups in the server's order, sessions inside", () => {
    const s = buildSections(items, "machine", counts());
    expect(s.map((x) => [x.kind, x.title, x.note])).toEqual([
      ["starred", "Starred", ""],
      ["yours", "Yours", "canvases and uploads you added"],
      ["m:m1", "vm0", "2 sessions"],
      ["m:m2", "macbook", "1 session"],
    ]);
    const vm0 = s[2]!;
    expect(vm0.blocks.map((b) => [b.head?.agent, b.items.map((i) => i.id)])).toEqual([
      ["claude-code", ["b"]],
      ["codex", ["c"]],
    ]);
    expect(rowOrder(s).map((i) => i.id)).toEqual(["a", "d", "b", "c", "e"]);
  });

  it("groups by author without session heads", () => {
    const s = buildSections(items, "author", counts({ authors: [{ key: "yours", total: 1, matching: 1, needs_you: 0 }] }));
    expect(s.map((x) => x.title)).toEqual(["Starred", "Yours", "From agents"]);
    expect(s[2]!.blocks[0]!.head).toBeUndefined();
  });

  it("is one list with None, while searching, and empty with nothing", () => {
    expect(buildSections(items, "none").map((x) => x.kind)).toEqual(["all"]);
    expect(rowOrder(buildSections(items, "machine", counts(), true)).map((i) => i.id)).toEqual(["a", "b", "c", "d", "e"]);
    expect(buildSections([], "none")).toEqual([]);
  });

  it("names a machine from its rows when the counts don't", () => {
    expect(buildSections([item("x")], "machine").map((x) => x.title)).toEqual(["vm0"]);
  });
});

describe("wording", () => {
  const now = 10 * 24 * 3_600_000;
  it.each([
    [now - 10_000, "now", "just now"],
    [now - 4 * 60_000, "4m", "4 minutes ago"],
    [now - 60 * 60_000, "1h", "1 hour ago"],
    [now - 3 * 24 * 3_600_000, "3d", "3 days ago"],
  ])("times %i as %s", (at, short, spoken) => {
    expect(shortAgo(at, now)).toBe(short);
    expect(spokenAgo(at, now)).toBe(spoken);
  });

  it("says what a row needs, naming the agent only where the heading doesn't", () => {
    expect(rowFlag(item("a", { open_questions: 1 }), false)).toBe("Codex asks a question");
    expect(rowFlag(item("a", { open_questions: 1 }), true)).toBe("Asks a question");
    expect(rowFlag(item("a", { status: "ready" }), false)).toBe("Codex wants your OK");
    expect(rowFlag(item("a", { needs_you: true }), true)).toBe("Needs you");
    expect(rowFlag(item("a"), true)).toBe("");
    expect(rowWhat(item("a", { posts: 3 }))).toBe("3 rounds · still working");
  });

  it("never says your own open upload or canvas is still working", () => {
    expect(rowWhat(item("a", { author: "yours" }))).toBe("");
    expect(rowWhat(item("a", { author: "yours", posts: 2 }))).toBe("2 rounds");
    expect(rowWhat(item("a", { author: "yours", status: "archived" }))).toBe("archived");
  });

  it("reads a row for screen readers", () => {
    expect(rowLabel(item("a", { open_questions: 1, updated_at: now - 7_200_000 }), false, now)).toBe(
      "Title a, still working, Codex asks a question, vm0, 2 hours ago",
    );
  });

  it("makes the result line and removes tags", () => {
    const f = { ...NO_FILTERS, need: true, machine: "m1", also: ["public" as const] };
    const tags = filterTags(f, () => "vm0");
    expect(tags.map((t) => t.label)).toEqual(["Needs you", "vm0", "Public"]);
    expect(removeTag(f, "machine").machine).toBe("");
    expect(removeTag(f, "also:public").also).toEqual([]);
    expect(resultCount({ matching: 2, total: 12 }, "")).toBe("2 of 12");
    expect(resultCount({ matching: 3, total: 12 }, " check")).toBe("3 of 12 match “check”");
  });

  it("says why the list is empty", () => {
    expect(emptyText({ ...NO_FILTERS, star: true, who: "agents", machine: "m1", need: true }, () => "vm0")).toBe(
      "Nothing starred from agents on vm0 needs you",
    );
    expect(emptyText({ ...NO_FILTERS, q: "zzz" }, () => "")).toBe("Nothing matches “zzz”");
  });

  it("counts what needs you in the tab title", () => {
    expect(tabTitle(0)).toBe("Cadenza");
    expect(tabTitle(2)).toBe("(2) Cadenza");
    expect(tabTitle(0, "Library")).toBe("Library · Cadenza");
    expect(tabTitle(2, "Checkout redesign")).toBe("(2) Checkout redesign · Cadenza");
  });
});
