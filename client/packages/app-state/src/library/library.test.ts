import { describe, expect, it, vi } from "vitest";
import type { LibraryCounts } from "@cadenza/app-transport/api";
import { libraryItem as item } from "@cadenza/app-transport/test/fakes";
import { NO_FILTERS, isFiltered, menuFilterCount, toQuery } from "./filters.ts";
import { toggleAlso } from "./filterOptions.ts";
import { buildSections, rowOrder } from "./sections.ts";
import { rowNeed } from "./rowkind.ts";
import { emptyText, filterTags, removeTag, resultCount } from "./filterWords.ts";
import { shortAgo, signedOutOf, spokenAgo, tabTitle } from "./wording.ts";
import { rowWhat } from "./rowWhat.ts";

const counts = (extra: Partial<LibraryCounts> = {}): LibraryCounts => ({
  total: 12,
  matching: 2,
  needs_you: 1,
  starred: 0,
  clients: [
    { key: "yours", total: 1, matching: 1, needs_you: 0 },
    { key: "m:m1", name: "vm0", total: 3, matching: 3, needs_you: 1 },
    { key: "m:m2", name: "macbook", total: 1, matching: 1, needs_you: 0 },
  ],
  agents: [],
  authors: [],
  ...extra,
});

describe("filters", () => {
  it("sends only what is set", () => {
    expect(toQuery(NO_FILTERS)).toEqual({});
    // However long a pasted text is, and never half an emoji.
    expect(new TextEncoder().encode(toQuery({ ...NO_FILTERS, q: "🚀".repeat(10_000) }).q)).toHaveLength(1024);
    expect(toQuery({ ...NO_FILTERS, q: `fix ${"a".repeat(10_000)}` }).q).toBe(`fix ${"a".repeat(252)}`);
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

  it("asks the server for archived artifacts only under Filter → Archived", () => {
    expect(toQuery(toggleAlso(NO_FILTERS, "archived"))).toEqual({ also: "archived" });
    expect(menuFilterCount(toggleAlso(NO_FILTERS, "archived"))).toBe(1);
  });
});

describe("sections", () => {
  const items = [
    item("a", { starred: true }),
    item("b", { session_id: "s2", agent: "claude-code", repo: "cadenza" }),
    item("c"),
    item("d", { author: "yours", session_id: undefined, groups: { client: "yours", author: "yours" } }),
    item("e", { machine: "macbook", machine_id: "m2", groups: { client: "m:m2", author: "agents" } }),
  ];

  it("puts Starred first, then the machine groups in the server's order, sessions inside", () => {
    const s = buildSections(items, "client", { counts: counts() });
    expect(s.map((x) => [x.kind, x.title, x.note])).toEqual([
      ["starred", "Starred", ""],
      ["yours", "Yours", "notes and uploads you added"],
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
    const s = buildSections(items, "author", {
      counts: counts({ authors: [{ key: "yours", total: 1, matching: 1, needs_you: 0 }] }),
    });
    expect(s.map((x) => x.title)).toEqual(["Starred", "Yours", "From agents"]);
    expect(s[2]!.blocks[0]!.head).toBeUndefined();
  });

  it("is one list with None, while searching, and empty with nothing", () => {
    expect(buildSections(items, "none").map((x) => x.kind)).toEqual(["all"]);
    expect(rowOrder(buildSections(items, "client", { counts: counts(), searching: true })).map((i) => i.id)).toEqual([
      "a",
      "b",
      "c",
      "d",
      "e",
    ]);
    expect(buildSections([], "none")).toEqual([]);
  });

  it("names a machine from its rows when the counts don't", () => {
    expect(buildSections([item("x")], "client").map((x) => x.title)).toEqual(["vm0"]);
  });

  it("puts your phones and browsers by name between Yours and the CLIs, with plain rows", () => {
    const yours = { author: "yours", session_id: undefined };
    const more = [
      ...items,
      item("p", { ...yours, client_id: "d_1", client_name: "Pixel 9", groups: { client: "c:Pixel 9", author: "yours" } }),
      item("q", { ...yours, client_id: "d_2", client_name: "Chrome on macOS", groups: { client: "c:Chrome on macOS", author: "yours" } }),
      item("r", { author: "shared", session_id: undefined, groups: { client: "shared", author: "shared" } }),
    ];
    const known = counts().clients;
    const s = buildSections(more, "client", {
      counts: counts({ clients: [...known, { key: "c:Pixel 9", name: "Pixel 9", total: 1, matching: 1, needs_you: 0 }] }),
    });
    expect(s.map((x) => [x.kind, x.title, x.note])).toEqual([
      ["starred", "Starred", ""],
      ["yours", "Yours", "notes and uploads you added"],
      ["c:Chrome on macOS", "Chrome on macOS", "what you added there"],
      ["c:Pixel 9", "Pixel 9", "what you added there"],
      ["m:m1", "vm0", "2 sessions"],
      ["m:m2", "macbook", "1 session"],
      ["shared", "Shared with you", ""],
    ]);
    expect(s[2]!.blocks.map((b) => [b.head, b.items.map((i) => i.id)])).toEqual([[undefined, ["q"]]]);
    expect(buildSections(more, "author", { counts: counts() }).map((x) => x.title)).toEqual([
      "Starred",
      "Yours",
      "From agents",
      "Shared with you",
    ]);
  });

  it("gives a heading with no rows to a group that only holds drafts", () => {
    const s = buildSections([item("x")], "client", { counts: counts(), also: ["c:Pixel 9", "yours", "m:m1"] });
    expect(s.map((x) => [x.title, x.blocks.length])).toEqual([
      ["Yours", 0],
      ["Pixel 9", 0],
      ["vm0", 1],
    ]);
    expect(rowOrder(s).map((i) => i.id)).toEqual(["x"]);
    expect(buildSections([], "none", { counts: counts(), also: ["yours"] })).toEqual([]);
  });
});

describe("wording", () => {
  const now = 10 * 24 * 3_600_000;
  it.each([
    [now - 10_000, "now", "just now"],
    [now - 60_000, "1m", "1 minute ago"],
    [now - 4 * 60_000, "4m", "4 minutes ago"],
    [now - 60 * 60_000, "1h", "1 hour ago"],
    [now - 3 * 24 * 3_600_000, "3d", "3 days ago"],
  ])("times %i as %s", (at, short, spoken) => {
    expect(shortAgo(at, now)).toBe(short);
    expect(spokenAgo(at, now)).toBe(spoken);
  });

  it("says the day of an old row without a new formatter for each: a long list compares them all at every key", () => {
    const now = new Date(2027, 0, 20, 12).getTime();
    const days = Array.from({ length: 366 }, (_, i) => new Date(2026, 0, 1 + i, 12).getTime()).filter((at) => now - at >= 7 * 86_400_000);
    const said = (month: "short" | "long") =>
      days.map((at) => new Date(at).toLocaleDateString("en", { month, day: "numeric", year: "numeric" }));
    const [short, long] = [said("short"), said("long")];
    const formatter = vi.spyOn(Date.prototype, "toLocaleDateString");
    // The one day of this year goes without it.
    const thisYear = (all: string[]) => all.map((d) => d.replace(", 2027", ""));
    expect(days.map((at) => shortAgo(at, now))).toEqual(thisYear(short));
    expect(days.map((at) => spokenAgo(at, now))).toEqual(thisYear(long));
    expect(formatter).not.toHaveBeenCalled();
    formatter.mockRestore();
  });

  it("says the year of a day in another year", () => {
    const now = new Date(2027, 0, 20, 12).getTime();
    const at = [new Date(2026, 10, 23).getTime(), new Date(2027, 0, 2).getTime()];
    expect(at.map((ms) => shortAgo(ms, now))).toEqual(["Nov 23, 2026", "Jan 2"]);
    expect(at.map((ms) => spokenAgo(ms, now))).toEqual(["November 23, 2026", "January 2"]);
  });

  it("names the source you are signed out of", () => {
    expect(signedOutOf("Home")).toBe("You're signed out of Home.");
  });

  it("says what a row needs and which agent asks, even under its session heading", () => {
    expect(rowNeed(item("a", { open_questions: 1 }))?.text ?? "").toBe("Codex asks a question");
    expect(rowNeed(item("a", { status: "ready", needs_you: true }))?.text ?? "").toBe("Codex wants your OK");
    // Answered and finished: nothing waits for you any more.
    expect(rowNeed(item("a", { status: "ready", needs_you: false }))).toBeNull();
    expect(rowNeed(item("a", { needs_you: true }))?.text ?? "").toBe("Needs you");
    expect(rowNeed(item("a"))?.text ?? "").toBe("");
    expect(rowNeed(item("a", { status: "ready", open_questions: 1 }))?.text ?? "").toBe("Codex wants your OK");
    expect(rowWhat(item("a", { posts: 3 }))).toBe("version 3");
  });

  it("never says a row is still working just because its thread is open (U-31)", () => {
    expect(rowWhat(item("a"))).toBe("");
    expect(rowWhat(item("a", { author: "yours", posts: 2 }))).toBe("version 2");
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
    const vm0 = () => "vm0";
    expect(emptyText({ ...NO_FILTERS, agent: "codex" }, vm0)).toBe("Nothing from Codex");
    expect(emptyText({ ...NO_FILTERS, machine: "m1" }, vm0)).toBe("Nothing from vm0");
    for (const more of [
      { agent: "codex", machine: "m1" },
      { agent: "codex", star: true },
      { machine: "m1", need: true },
      { agent: "codex", also: ["only_you" as const] },
      { who: "agents" as const },
      { session: "s1" },
      { star: true },
    ])
      expect(emptyText({ ...NO_FILTERS, ...more }, vm0)).toBe("Nothing found");
    expect(emptyText({ ...NO_FILTERS, q: "zzz" }, () => "")).toBe("Nothing matches “zzz”");
  });

  it("counts what needs you in the tab title", () => {
    expect(tabTitle(0)).toBe("Cadenza");
    expect(tabTitle(2)).toBe("(2) Cadenza");
    expect(tabTitle(0, "Library")).toBe("Library · Cadenza");
    expect(tabTitle(2, "Checkout redesign")).toBe("(2) Checkout redesign · Cadenza");
  });
});
