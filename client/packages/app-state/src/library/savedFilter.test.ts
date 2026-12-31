import { describe, expect, it } from "vitest";
import { libItem, yourItem } from "../test/library.ts";
import { filterSaved } from "./savedFilter.ts";
import { EMPTY_FILTER, toLibraryQuery, type LibraryFilter } from "./sourceFilter.ts";

const items = [
  libItem("refunds", { title: "Refunds: the plan", needs_you: true, starred: true }),
  libItem("other", { title: "Checkout", machine: "build-box", machine_id: "m2", agent: "codex", repo: "https://x/acme/api.git" }),
  libItem("ok", { title: "Done", status: "approved", public: true, access: { mode: "level", grants: 0 } }),
  yourItem("mine", { title: "My notes", access: { mode: "creator", grants: 1 } }),
  libItem("alone", { title: "Alone", access: { mode: "only_you", grants: 0, title_only: false } }),
  libItem("sent", { title: "From Ana", author: "shared", groups: { client: "shared", author: "shared" } }),
];

describe("filterSaved", () => {
  it("reads as much of a pasted text as is sent to the server", () => {
    const f = { ...EMPTY_FILTER, q: "refunds".padEnd(256) + "missing" };
    expect(toLibraryQuery(f, "home")?.q).toBe("refunds");
    expect(filterSaved(items, f).map((i) => i.id)).toEqual(["refunds"]);
  });

  it.each<[string, Partial<LibraryFilter>, string[]]>([
    ["nothing set keeps every row", {}, ["refunds", "other", "ok", "mine", "alone", "sent"]],
    ["needs you", { need: true }, ["refunds"]],
    ["starred", { star: true }, ["refunds"]],
    ["yours", { who: "yours" }, ["mine"]],
    ["from agents", { who: "agents" }, ["refunds", "other", "ok", "alone"]],
    ["shared with you", { who: "shared" }, ["sent"]],
    ["one agent", { agent: "codex" }, ["other"]],
    ["only you", { also: ["only_you"] }, ["alone"]],
    ["one agent, only you", { agent: "claude-code", also: ["only_you"] }, ["alone"]],
    ["one machine", { where: { source: "home", machine: "m2" } }, ["other"]],
    ["public", { also: ["public"] }, ["ok"]],
    ["readable by agents", { also: ["readable"] }, ["mine"]],
    ["approved", { also: ["approved"] }, ["ok"]],
    ["archived", { also: ["archived"] }, []],
    ["the start of a title's word", { q: "REF pl" }, ["refunds"]],
    ["not the middle of one", { q: "funds" }, []],
    ["part of a machine, agent or repo name", { q: "box dex api" }, ["other"]],
    ["the owner in a repo's address", { q: "acme" }, ["other"]],
    ["filters together", { q: "refunds", who: "yours" }, []],
  ])("%s", (_, f, want) => {
    expect(filterSaved(items, { ...EMPTY_FILTER, ...f }).map((i) => i.id)).toEqual(want);
  });

  it("counts as readable by agents only what the owner opened to them, not what the level gives", () => {
    const access = (mode: string, more: object = {}) => ({ access: { mode, grants: 0, usual: false, ...more } });
    const saved = [
      libItem("level", access("machine", { machine: "vm0", usual: true })),
      libItem("everything", access("all", { usual: true })),
      libItem("other-machine", access("machine", { machine: "laptop" })),
      libItem("all", access("all")),
      libItem("granted", access("machine", { machine: "vm0", grants: 1 })),
      libItem("closed", access("only_you")),
      // From a server that doesn't say what is usual.
      libItem("old-level", { access: { mode: "machine", machine: "vm0", grants: 0 } }),
      libItem("old-all", { access: { mode: "all", grants: 0 } }),
    ];
    const kept = filterSaved(saved, { ...EMPTY_FILTER, also: ["readable"] }).map((i) => i.id);
    expect(kept).toEqual(["other-machine", "all", "granted", "old-all"]);
  });

  it.each<[string, string[]]>([
    ["deepseek", ["draft"]],
    ["DeepSeek Harness", ["draft"]],
    ["seek dra", ["draft"]],
    ["dsh", ["draft"]],
    ["claude code", ["plan"]],
    ["claude harness", []],
  ])("finds %s by agent key or display name", (q, want) => {
    const saved = [libItem("draft", { title: "Draft", agent: "dsh" }), libItem("plan", { title: "Plan", agent: "claude-code" })];
    expect(filterSaved(saved, { ...EMPTY_FILTER, q }).map((i) => i.id)).toEqual(want);
  });

  it.each<[string, string[]]>([
    ["da nang", ["city", "plain"]],
    ["Đà Nẵng", ["city"]],
    ["ke ho", ["plan"]],
    ["kế", ["plan"]],
    ["munchen", ["plain"]],
    ["会议", ["zh"]],
    ["ข้าว", ["thai"]],
    ["طلاق", []],
    ["الإطلاق", ["arabic"]],
    ["🔥", ["zh"]],
    ["%", []],
    ["one two three four five six seven eight nine", ["long"]],
  ])("finds %s as the server does, however the accents were typed", (q, want) => {
    const saved = [
      libItem("city", { title: "Đà Nẵng" }),
      libItem("plain", { title: "Da Nang", machine: "VM-MÜNCHEN" }),
      libItem("plan", { title: "Kế hoạch" }),
      libItem("zh", { title: "北京会议🔥" }),
      libItem("thai", { title: "ฉันกินข้าวแล้ว" }),
      libItem("arabic", { title: "خطة الإطلاق" }),
      libItem("long", { title: "One two three four five six seven eight" }),
    ];
    for (const form of ["NFC", "NFD"]) {
      const typed = saved.map((i) => ({ ...i, title: i.title.normalize(form), machine: i.machine.normalize(form) }));
      for (const search of [q.normalize("NFC"), q.normalize("NFD")])
        expect(filterSaved(typed, { ...EMPTY_FILTER, q: search }).map((i) => i.id)).toEqual(want);
    }
  });
});

it("keeps under Only you no row with an open invitation or link, as its sign says", () => {
  const access = { mode: "only_you", grants: 0, title_only: false };
  const saved = [
    libItem("alone", { access }),
    libItem("closed", { access, invited: 0, links: 0 }),
    libItem("invited", { access, invited: 1 }),
    libItem("link", { access, links: 1 }),
    libItem("hidden", { access: { mode: "all", grants: 0 }, unpublished: true, links: 1 }),
  ];
  expect(filterSaved(saved, { ...EMPTY_FILTER, also: ["only_you"] }).map((i) => i.id)).toEqual(["alone", "closed"]);
});

it("no longer keeps a row as public once its last open page has ended", () => {
  const until = (public_until: number) => libItem("page", { public: true, public_until });
  const kept = (it: ReturnType<typeof libItem>) => filterSaved([it], { ...EMPTY_FILTER, also: ["public"] }).length;
  expect([kept(until(Date.now() + 60_000)), kept(until(Date.now() - 1))]).toEqual([1, 0]);
});
