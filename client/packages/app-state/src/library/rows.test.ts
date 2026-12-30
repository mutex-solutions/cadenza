import { describe, expect, it } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { libItem, yourItem } from "../test/library.ts";
import type { GroupBy } from "./filters.ts";
import { bandDetail, libraryRows, type LibraryRow, type SourceLibrary } from "./rows.ts";
import { EMPTY_VIEW, sortView } from "./view.ts";

const HOUR = 3600_000;
const NOW = 10 * HOUR;

function lib(id: string, items: LibraryItem[], over: Partial<SourceLibrary> = {}): SourceLibrary {
  return {
    source: { id, name: id === "home" ? "Home" : "Mutex", host: `${id}.example`, mode: "Local" },
    signedIn: true,
    reachable: true,
    items,
    machines: [
      { id: "m1", name: "vm0", online: true },
      { id: "m2", name: "build-1", online: false, seenAgo: "3 h" },
    ],
    ...over,
  };
}

/** A short text per row, to compare whole lists at a glance. */
function show(rows: LibraryRow[]): string[] {
  return rows.map((r) => {
    switch (r.kind) {
      case "starred":
        return "★ Starred";
      case "newer":
        return "newer server";
      case "day":
        return `= ${r.title}`;
      case "band":
        return `# ${r.name} — ${r.detail}${r.signedOut ? " [out]" : ""}`;
      case "group":
        return `## ${r.title}${r.detail ? ` — ${r.detail}` : ""}`;
      case "session":
        return `> ${r.agent} ${r.repo} ${r.when}`;
      case "older":
        return `Older sessions · ${r.count}${r.open ? " [open]" : ""}`;
      case "more":
        return `+${r.more} ${r.what}${r.fewer ? " -fewer" : ""}`;
      case "item":
        return `${r.item.id}${r.showSource ? " +source" : ""}${r.done ? " done" : ""}`;
    }
  });
}

const homeItems = [
  yourItem("y1"),
  libItem("a1", { updated_at: 8 * HOUR }),
  libItem("a2", { session_id: "s2", agent: "codex", repo: "infra", updated_at: 9 * HOUR }),
  libItem("a3", { updated_at: 7 * HOUR }),
  libItem("b1", { machine_id: "m2", groups: { client: "m:m2", author: "agents" } }),
  libItem("sh1", { author: "person", groups: { client: "shared", author: "shared" }, session_id: undefined }),
];

describe("libraryRows with one source", () => {
  it.each<[GroupBy, string[]]>([
    [
      "client",
      [
        "## Yours — notes and uploads you added",
        "y1",
        "## vm0 — online · 2 sessions",
        "> Claude Code shop-web 2h",
        "a1",
        "a3",
        "> Codex infra 1h",
        "a2",
        "## build-1 — offline · seen 3 h ago · 1 session",
        "> Claude Code shop-web 9h",
        "b1",
        "## Shared with you",
        "sh1",
      ],
    ],
    ["author", ["## Yours", "y1", "## From agents", "a1", "a2", "a3", "b1", "## Shared with you", "sh1"]],
    ["none", ["y1", "a1", "a2", "a3", "b1", "sh1"]],
  ])("groups by %s, with no band", (groupBy, want) => {
    expect(show(libraryRows([lib("home", homeItems)], groupBy, { now: NOW }))).toEqual(want);
  });

  it("says only when a computer was last seen while the server can't be reached", () => {
    const heading = (seenAgo?: string) => {
      const machines = [{ id: "m1", name: "vm0", online: false, ...(seenAgo ? { seenAgo } : {}) }];
      return show(libraryRows([lib("home", [libItem("a1")], { reachable: false, machines })], "client", { now: NOW }))[0];
    };
    expect(heading("3 h")).toBe("## vm0 — seen 3 h ago · 1 session");
    expect(heading("now")).toBe("## vm0 — seen a moment ago · 1 session");
    expect(heading()).toBe("## vm0 — offline · 1 session");
  });

  it("puts machines in the server's order and names unknown ones from the counts", () => {
    const counts = {
      total: 2,
      matching: 2,
      needs_you: 0,
      starred: 0,
      agents: [],
      authors: [],
      clients: [
        { key: "m:m9", name: "old-box", total: 1, matching: 1, needs_you: 0 },
        { key: "m:m1", total: 1, matching: 1, needs_you: 0 },
      ],
    };
    const items = [libItem("a1"), libItem("z1", { machine_id: "m9", session_id: "s9", groups: { client: "m:m9", author: "agents" } })];
    const rows = show(libraryRows([lib("home", items, { counts })], "client", { now: NOW }));
    expect(rows.filter((r) => r.startsWith("##"))).toEqual(["## old-box — offline · 1 session", "## vm0 — online · 1 session"]);
  });
});

describe("libraryRows with phones and browsers", () => {
  const pixel = yourItem("p1", { client_id: "d_1", client_name: "Pixel 9", groups: { client: "c:Pixel 9", author: "yours" } });
  const chrome = yourItem("c1", {
    client_id: "d_2",
    client_name: "Chrome on macOS",
    groups: { client: "c:Chrome on macOS", author: "yours" },
  });

  it("lists each by name between Yours and the CLIs, in the server's order", () => {
    const group = (key: string, name?: string) => ({ key, ...(name ? { name } : {}), total: 1, matching: 1, needs_you: 0 });
    const counts = {
      total: 4,
      matching: 4,
      needs_you: 0,
      starred: 0,
      agents: [],
      authors: [],
      clients: [group("yours"), group("c:Chrome on macOS", "Chrome on macOS"), group("c:Pixel 9", "Pixel 9"), group("m:m1", "vm0")],
    };
    const rows = show(libraryRows([lib("home", [pixel, libItem("a1"), yourItem("y1"), chrome], { counts })], "client", { now: NOW }));
    expect(rows).toEqual([
      "## Yours — notes and uploads you added",
      "y1",
      "## Chrome on macOS — what you added there",
      "c1",
      "## Pixel 9 — what you added there",
      "p1",
      "## vm0 — online · 1 session",
      "> Claude Code shop-web 9h",
      "a1",
    ]);
  });

  it("names a client from its rows when the counts don't, and keeps them with Yours by author", () => {
    expect(show(libraryRows([lib("home", [pixel])], "client", { now: NOW }))).toEqual(["## Pixel 9 — what you added there", "p1"]);
    expect(show(libraryRows([lib("home", [pixel, yourItem("y1")])], "author", { now: NOW }))).toEqual(["## Yours", "p1", "y1"]);
  });
});

describe("libraryRows with several sources", () => {
  const mutex = lib("mutex", [libItem("x1", { starred: true }), libItem("x2", { needs_you: true, open_questions: 1 })], {
    source: { id: "mutex", name: "Mutex", host: "cadenza.mutex.solutions", mode: "Hosted" },
  });
  it("shows Starred first with source names, then a band per source", () => {
    const rows = show(libraryRows([lib("home", [yourItem("y1", { starred: true }), libItem("a1")]), mutex], "client", { now: NOW }));
    expect(rows).toEqual([
      "★ Starred",
      "y1 +source",
      "x1 +source",
      "# Home — home.example · Local",
      "## vm0 — online · 1 session",
      "> Claude Code shop-web 9h",
      "a1",
      "# Mutex — cadenza.mutex.solutions · Hosted · 1 needs you",
      "## vm0 — online · 1 session",
      "> Claude Code shop-web 9h",
      "x2",
    ]);
  });
  it("puts a filtered list in one box in its order: no heading says that all of it is starred", () => {
    const libs = [lib("home", [libItem("a1"), libItem("a2", { starred: true }), libItem("a3")]), mutex];
    for (const by of ["date", "none"] as const) {
      expect(show(libraryRows(libs, by, { now: NOW, limited: false }))).toEqual([
        "# Home — home.example · Local",
        "a1",
        "a2",
        "a3",
        "# Mutex — cadenza.mutex.solutions · Hosted · 1 needs you",
        "x1",
        "x2",
      ]);
    }
    expect(show(libraryRows(libs, "none", { now: NOW, limited: true }))[0]).toBe("★ Starred");
  });
  it.each(["client", "author"] as const)("keeps starred matches in their %s group under a filter", (by) => {
    const rows = libraryRows([mutex], by, { now: NOW, limited: false });
    expect(rows.map((r) => r.kind)).not.toContain("starred");
    expect(rows[0]?.kind).toBe("group");
    expect(rows.flatMap((r) => (r.kind === "item" ? [r.item.id] : []))).toEqual(["x1", "x2"]);
    expect(rows.find((r) => r.kind === "item")?.item.starred).toBe(true);
  });
  it.each(["client", "author", "date", "none"] as const)("is one list per source in a search, also grouped by %s", (by) => {
    const libs = [lib("home", [libItem("a1"), yourItem("y1"), libItem("a2", { starred: true })]), mutex];
    expect(show(libraryRows(libs, by, { now: NOW, limited: false, searching: true }))).toEqual([
      "# Home — home.example · Local",
      "a1",
      "y1",
      "a2",
      "# Mutex — cadenza.mutex.solutions · Hosted · 1 needs you",
      "x1",
      "x2",
    ]);
  });
  it("shows a signed-out source as a band with nothing under it", () => {
    const rows = show(libraryRows([lib("home", [libItem("a1")]), { ...mutex, signedIn: false }], "none", { now: NOW }));
    expect(rows).toEqual(["# Home — home.example · Local", "a1", "# Mutex — cadenza.mutex.solutions · Signed out [out]"]);
  });
  it("keeps keys unique", () => {
    const rows = libraryRows([lib("home", homeItems), lib("mutex", homeItems)], "client", { now: NOW });
    expect(new Set(rows.map((r) => r.key)).size).toBe(rows.length);
  });
});

describe("bandDetail", () => {
  it.each<[Partial<SourceLibrary>, string]>([
    [{}, "home.example · Local · nothing yet"],
    [{ items: [libItem("a")] }, "home.example · Local"],
    [{ items: [libItem("a", { needs_you: true }), libItem("b", { needs_you: true })] }, "home.example · Local · 2 need you"],
    [{ reachable: false, staleFor: "2 h" }, "home.example · can't reach it · last updated 2 h ago"],
    [{ reachable: false, staleFor: "now" }, "home.example · can't reach it · last updated a moment ago"],
    [{ reachable: false }, "home.example · can't reach it · showing what was saved"],
    [{ signedIn: false }, "home.example · Signed out"],
  ])("%o → %s", (over, want) => {
    expect(bandDetail(lib("home", [], over))).toBe(want);
  });
  it("says the address once when the source is named after it", () => {
    const src = { id: "ip", name: "192.168.1.5", host: "192.168.1.5:8790", mode: "Public" };
    expect(bandDetail({ ...lib("ip", []), source: src })).toBe(":8790 · Public · nothing yet");
    expect(bandDetail({ ...lib("ip", []), source: { ...src, host: "192.168.1.5" } })).toBe("Public · nothing yet");
  });
  it("calls a source nothing until its server has said what it is", () => {
    const src = { id: "ip", name: "Home", host: "home.example" };
    expect(bandDetail({ ...lib("ip", [libItem("a")]), source: src })).toBe("home.example");
    expect(bandDetail({ ...lib("ip", []), source: src })).toBe("home.example · nothing yet");
    expect(bandDetail({ ...lib("ip", [libItem("a")]), source: { ...src, name: "home.example" } })).toBe("");
  });
  it("names a session's repo by its short name and the session by its short id", () => {
    const item = libItem("a1", { repo: "https://github.com/acme/shop-web.git", session_id: "ses_3f2a9b" });
    const s = libraryRows([lib("home", [item])], "client", { now: NOW }).find((r) => r.kind === "session");
    expect(s).toMatchObject({ repo: "shop-web", short: "3f2a", agentId: "claude-code", agent: "Claude Code" });
  });
});

it("looks at each row a few times, however many sessions there are", () => {
  let looks = 0;
  const rows = Array.from({ length: 400 }, (_, n) => {
    const it = libItem(`a${n}`, { session_id: `s${n % 200}`, updated_at: NOW - n });
    const { groups } = it;
    return Object.defineProperty(it, "groups", { enumerable: true, get: () => (looks++, groups) });
  });
  const view = sortView({ ...EMPTY_VIEW, pages: rows }, NOW);
  looks = 0;
  const shown = libraryRows([lib("home", view.items, { view })], "client", { now: NOW, limited: true });
  expect(shown.filter((r) => r.kind === "session")).toHaveLength(200);
  expect(looks).toBeLessThan(10 * rows.length);
});
