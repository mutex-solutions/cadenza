import { describe, expect, it } from "vitest";
import type { ReplyView, ThreadSummary } from "@cadenza/app-transport/api";
import { crumbs, markersOf, metaLine, roundTabs, tabScrollX } from "./artifactView";

const t: ThreadSummary = {
  id: "t1",
  title: "x",
  status: "active",
  machine: "vm0",
  agent: "claude-code",
  posts: 1,
  kind: "post",
  open_questions: 0,
  updated_at: 0,
};

describe("crumbs", () => {
  it("names the source only when there are several", () => {
    expect(crumbs(t)).toEqual(["vm0", "Claude Code"]);
    expect(crumbs(t, "Mutex")).toEqual(["Mutex", "vm0", "Claude Code"]);
  });
  it("puts a page you made from a template under Yours", () => {
    expect(crumbs({ ...t, kind: "page", machine: "", agent: "" })).toEqual(["Yours"]);
  });
});

describe("markersOf", () => {
  const reply = (id: string, kind: string, post?: string, spot = true): ReplyView =>
    ({ id, kind, thread: "t1", post, spot: spot ? { attachment: 0 } : undefined, created_at: 0, delivered: false }) as ReplyView;
  it("numbers pinned comments across posts and skips everything else", () => {
    const out = markersOf([
      reply("a", "comment", "p1"),
      reply("b", "note", "p1"),
      reply("c", "comment", "p2"),
      reply("d", "comment", "p1", false),
    ]);
    expect(out).toEqual({
      p1: [{ id: "a", spot: { attachment: 0 }, label: "1" }],
      p2: [{ id: "c", spot: { attachment: 0 }, label: "2" }],
    });
  });
  it("takes any post id, also one that every object has", () => {
    for (const id of ["__proto__", "constructor", "toString"]) {
      const out = markersOf([reply("a", "comment", id), reply("b", "comment", id)]);
      expect(out[id]?.map((m) => m.id)).toEqual(["a", "b"]);
    }
    expect(markersOf([]).constructor).toBeUndefined();
  });
  it("numbers a request for changes that names a part", () => {
    const r = { ...reply("a", "answer", "p1"), question: "q1", verdict: "request_changes" };
    expect(markersOf([r])).toEqual({ p1: [{ id: "a", spot: { attachment: 0 }, label: "1" }] });
  });
});

describe("roundTabs and metaLine", () => {
  const t = {
    id: "a",
    title: "Checkout",
    status: "active",
    machine: "vm0",
    agent: "claude-code",
    posts: 2,
    open_questions: 0,
    updated_at: 0,
    kind: "post",
  };
  const posts = [{ id: "p1" }, { id: "p2" }];
  it("names rounds oldest first", () => {
    expect(roundTabs(posts)).toEqual([
      { value: "p1", label: "Version 1" },
      { value: "p2", label: "Version 2" },
    ]);
  });
  it("titles a version that has a title of its own or a summary", () => {
    const titled = [
      { id: "p1", title: "Checkout" },
      { id: "p2", title: "Layout options" },
      { id: "p3", title: "Checkout", summary: "Renamed the field." },
    ];
    expect(roundTabs(titled, [], "Checkout").map((x) => x.label)).toEqual([
      "Version 1",
      "Version 2 · Layout options",
      "Version 3 · Renamed the field",
    ]);
  });
  it("says which round of how many, and when", () => {
    expect(metaLine(t, posts, "p2", "4m")).toBe("4m ago");
    expect(metaLine(t, posts, "p1", "now")).toBe("version 1 of 2 · just now");
    expect(metaLine(t, [{ id: "p1" }], "p1", "2h")).toBe("2h ago");
  });
  it("counts only work versions: a decision between them is a named question tab", () => {
    const mixed = [{ id: "p1" }, { id: "d1", title: "Purple sign?", attachments: [{ template: "decision" }] as never }, { id: "p2" }];
    expect(roundTabs(mixed, [{ id: "q", post_id: "d1", status: "open" } as never]).map((x) => x.label)).toEqual([
      "Version 1",
      "? Purple sign?",
      "Version 2",
    ]);
    expect(metaLine({ ...t, posts: 3 }, mixed, "p2", "4m")).toBe("4m ago");
    expect(metaLine({ ...t, posts: 3 }, mixed, "d1", "4m")).toBe("version 1 of 2 · 4m ago");
  });
  it("calls a canvas by its version and an upload a file", () => {
    expect(metaLine({ ...t, kind: "canvas" }, [{ id: "v1" }, { id: "v2" }, { id: "v3" }], "v3", "2h")).toBe("Note · 2h ago");
    expect(metaLine({ ...t, kind: "canvas" }, [{ id: "v1" }, { id: "v2" }, { id: "v3" }], "v1", "2h")).toBe(
      "Note · version 1 of 3 · 2h ago",
    );
    expect(metaLine({ ...t, kind: "upload" }, [{ id: "f" }], "f", "3h")).toBe("File · 3h ago");
  });
});

describe("tabScrollX (QA F14)", () => {
  it("centres the chosen round tab, within the row's ends", () => {
    expect(tabScrollX({ x: 900, width: 100 }, 400, 1200)).toBe(750);
    expect(tabScrollX({ x: 1100, width: 100 }, 400, 1200)).toBe(800);
    expect(tabScrollX({ x: 20, width: 100 }, 400, 1200)).toBe(0);
    expect(tabScrollX({ x: 20, width: 100 }, 400, 300)).toBe(0);
  });
});
