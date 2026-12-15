import { describe, expect, it } from "vitest";
import type { ReplyView, ThreadSummary } from "@cadenza/app-transport/api";
import { crumbs, markersOf } from "./artifactView";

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
});
