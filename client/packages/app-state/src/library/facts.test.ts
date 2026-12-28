import { describe, expect, it } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { rowNewLabel } from "../recent/wording.ts";
import { LIBRARY_ROWS, ROWS_NOW } from "../test/libraryRows.ts";
import { rowFacts, type FactsOptions } from "./facts.ts";

const at = (n: number, more: Partial<LibraryItem> = {}): LibraryItem => ({ ...LIBRARY_ROWS[n]!, ...more });

/** A row in one line, as it stands: name | type | details | [sign] words | what waits | time. */
function line(it: LibraryItem, o: Partial<FactsOptions> = {}): string {
  const f = rowFacts(it, { now: ROWS_NOW, wide: true, ...o });
  const see = f.see ? [`[${f.see.icon}]`, ...f.see.words.join(" · ").split(" ")].join(" ").trim() : "";
  return [f.from.name, f.type, f.details.join(" "), see, f.wait?.text ?? "", f.when].join(" | ");
}

describe("what a library row says", () => {
  it.each<[string, LibraryItem, string, Partial<FactsOptions>?]>([
    ["an agent's work, nothing special", at(2), "Codex | Test report | shop-web macbook | [agents] |  | 1h"],
    ["your own, nothing special", at(5), "You | Drawing | v4 Chrome on Linux | [me] |  | 5h"],
    ["a long Vietnamese title", at(8), "Codex | Bug fix | v2 shop-web macbook | [agents] |  | 1d"],
    ["no agent known", at(24), "Agent | Post | macbook | [agents] |  | Dec 17"],
    ["hidden from agents", at(29), "Codex | Incident | shop-api macbook | [me] Only you |  | Dec 10"],
    ["one agent only", at(34), "Codex | Notes | shop-api macbook | [agents] Only its agent | Approved | Nov 21"],
    ["yours, open to one computer", at(26), "You | 3 files | 8.0 MB Chrome on Linux | [agents] Agents on vm0 |  | Dec 15"],
    [
      "more agents were let in",
      at(28, { wants_ok: false, needs_you: false, status: "active" }),
      "Claude Code | Plan | shop-api macbook | [agents] macbook + 2 more |  | Dec 11",
    ],
    ["all your agents", at(31), "Claude Code | Design notes | v3 shop-web macbook | [agents] All my agents |  | Dec 8"],
    ["shared with people", at(16), "Claude Code | Notes | macbook | [people] 3 people · 1 invited |  | 4d"],
    ["invited, nobody in yet", at(30), "You | Note | v2 Chrome on Linux | [people] 1 invited |  | Dec 9"],
    ["a link is open, nobody in yet", at(5, { links: 1 }), "You | Drawing | v4 Chrome on Linux | [people] |  | 5h"],
    ["a link is open, hidden from agents", at(29, { links: 1 }), "Codex | Incident | shop-api macbook | [people] |  | Dec 10"],
    ["the last link was closed", at(5, { links: 0, invited: 0 }), "You | Drawing | v4 Chrome on Linux | [me] |  | 5h"],
    ["shared with you", at(19), "Minh Tran | Note | v6 | [people] Can view |  | 5d"],
    ["a copy sent to you", at(21), "Linh Pham | Plan |  | [people] Copy |  | Dec 20"],
    ["a copy you sent", at(32, { sent: 1 }), "You | PDF | 3 pages 212 KB Chrome on Linux | [people] 1 copy sent |  | Dec 4"],
    ["public", at(12), "Claude Code | Before & after | v2 shop-web macbook | [globe] Public · by Claude Code |  | 2d"],
    [
      "public, where there is less room",
      at(12),
      "Claude Code | Before & after | v2 shop-web macbook | [globe] Public |  | 2d",
      { wide: false },
    ],
    ["needs you", at(0), "Claude Code | Before & after | v2 shop-web macbook | [agents] | Claude Code wants your OK | 15m"],
    ["somebody else asks", at(9), "You | DOCX | 906 KB Chrome on Linux | [me] | Codex asks for access | 1d"],
    [
      "changed since you saw it",
      at(20),
      "Claude Code | Plan | v4 shop-api macbook | [agents] | Updated | 6d",
      { newLabel: "updated since you opened it" },
    ],
    ["changes requested", at(20), "Claude Code | Plan | v4 shop-api macbook | [agents] | Changes requested | 6d"],
    ["a draft", at(1), "You | Note | Chrome on Linux | [me] | Draft · not published | 50m"],
    ["new", at(2), "Codex | Test report | shop-web macbook | [agents] | New | 1h", { newLabel: "new" }],
    ["not saved here", at(5), "You | Drawing | v4 Chrome on Linux | [me] | Not saved | 5h", { unsaved: true }],
    [
      "asked, and not saved here",
      at(4),
      "Claude Code | Plan | v3 shop-web macbook | [agents] | Claude Code asks a question · not saved | 3h",
      { unsaved: true },
    ],
    ["answered under Needs you", at(4), "Claude Code | Plan | v3 shop-web macbook | [agents] | Done | 3h", { done: true }],
    ["from one of several sources", at(2), "Codex | Test report | Home shop-web macbook | [agents] |  | 1h", { source: "Home" }],
  ])("%s", (_case, it, want, o) => {
    expect(line(it, o)).toBe(want);
  });

  it("keeps the short words of the sidebar short, and names who asks unless it is who made it", () => {
    const short = (n: number, o: Partial<FactsOptions> = {}) => rowFacts(at(n), { now: ROWS_NOW, ...o }).wait?.short;
    expect([short(0), short(4), short(9), short(1), short(20)]).toEqual([
      "Wants your OK",
      "Asks a question",
      "Codex asks for access",
      "Draft",
      "Changes requested",
    ]);
  });

  it("tells a screen reader and the tooltips all of it", () => {
    const f = rowFacts(at(16), { now: ROWS_NOW, newLabel: "new" });
    expect(f.from.tip).toBe("From Claude Code · macbook · session b3a9");
    expect(f.see?.tip).toBe("Who can see it: you, agents on macbook, 3 people, 1 invited");
    expect(f.label).toBe(
      "Tóm tắt phản hồi của khách hàng tháng 12, from Claude Code, macbook, Notes, " +
        "Who can see it: you, agents on macbook, 3 people, 1 invited, 4 days ago, new",
    );
    expect(rowFacts(at(0), { now: ROWS_NOW }).label).toContain("Before & after version 2");
  });

  it("tells a screen reader of an open link, never who has it", () => {
    const tip = (more: Partial<LibraryItem>) => rowFacts(at(5, more), { now: ROWS_NOW }).see?.tip;
    expect(tip({ links: 1 })).toBe("Who can see it: you, 1 open link");
    expect(tip({ invited: 1, links: 2 })).toBe("Who can see it: you, 1 invited, 2 open links");
  });

  it("calls an agent that gave no name an agent, with the mark of one nobody knows", () => {
    const f = rowFacts(at(2, { agent: "other", wants_ok: true }), { now: ROWS_NOW });
    expect([f.from.name, f.from.mark, f.from.agent, f.wait?.text]).toEqual(["Agent", "unknown", undefined, "Agent wants your OK"]);
  });

  it("says that a row is starred, except under Starred", () => {
    const said = (o: Partial<FactsOptions>) => {
      const f = rowFacts(at(4, { starred: true, title: "Pick" }), { now: ROWS_NOW, ...o });
      return [f.starred, f.label.split(", ")[1]];
    };
    expect(said({ said: "Needs you" })).toEqual([true, "starred"]);
    expect(said({ said: "Starred" })).toEqual([false, "from Claude Code"]);
  });

  it("leaves out what the headings above it say, for the eye and the ear, and keeps it in the tooltip", () => {
    const f = rowFacts(at(20), { now: ROWS_NOW, said: "macbook\nshop-api" });
    expect(f.details).toEqual(["v4"]);
    expect(f.label).toMatch(/PostgreSQL 17, from Claude Code, Plan version 4, /);
    expect(f.from.tip).toBe("From Claude Code · shop-api · macbook · session e81c");
    // Its computer, but another project.
    expect(rowFacts(at(20), { now: ROWS_NOW, said: "macbook\nshop-web" }).details).toEqual(["v4", "shop-api"]);
    expect(rowFacts(at(5), { now: ROWS_NOW, said: "Chrome on Linux" }).label).toContain("from you, Drawing");
  });

  it("puts each word beside the sign apart, so that Public can stay when the rest leaves", () => {
    const f = rowFacts(at(12, { shared_with: 1 }), { now: ROWS_NOW, wide: true });
    expect(f.see?.words).toEqual(["Public", "by Claude Code", "1 person"]);
  });

  it("does not say twice that a copy came from somebody", () => {
    expect(rowFacts(at(21), { now: ROWS_NOW }).label).toMatch(/from Linh Pham, Plan, A copy, /);
  });

  it("calls new only what is new, and says of the rest that it was updated", () => {
    const says = (more: Partial<LibraryItem>, opened?: number) => {
      const it = at(2, { unread: true, ...more });
      const entries = opened ? [{ kind: "artifact" as const, id: it.id, source: "", title: "", url: "", openedAt: opened }] : [];
      const newLabel = rowNewLabel(it, entries as never, "");
      const f = rowFacts(it, { now: ROWS_NOW, newLabel });
      return [f.wait?.text, f.label.split(", ").at(-1)];
    };
    expect(says({})).toEqual(["New", "new"]);
    expect(says({ posts: 2 })).toEqual(["Updated", "updated"]);
    expect(says({}, 1)).toEqual(["Updated", "updated since you opened it"]);
  });

  it("claims nothing a server before it doesn't say, and tells the usual by the computer then", () => {
    expect(rowFacts(at(2, { access: undefined }), { now: ROWS_NOW }).see).toBeUndefined();
    expect(line(at(2, { access: { mode: "machine", machine: "macbook", grants: 0 } }))).toContain("| [agents] |");
    expect(line(at(2, { access: { mode: "machine", machine: "vm0", grants: 0 } }))).toContain("| [agents] Agents on vm0 |");
    expect(line(at(5, { access: { mode: "only_you", grants: 0 } }))).toContain("| [me] |");
    expect(line(at(21, { from: undefined }), { sender: "Linh Pham" })).toBe("Linh Pham | Plan |  | [people] Copy |  | Dec 20");
  });

  it("says of an access level what its words don't: agents are allowed", () => {
    expect(rowFacts(at(2, { access: { mode: "level", grants: 0 } }), { now: ROWS_NOW }).label).toContain(
      "you, access level, Agents allowed",
    );
  });

  it("shows a page as public only until it ends", () => {
    const it = at(25, { public_until: ROWS_NOW + 1 });
    expect(rowFacts(it, { now: ROWS_NOW }).see?.icon).toBe("globe");
    expect(rowFacts(it, { now: ROWS_NOW + 1 }).see?.icon).toBe("agents");
  });
});
