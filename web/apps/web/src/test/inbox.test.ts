import { describe, expect, it } from "vitest";
import type { ThreadSummary } from "@cadenza/core";
import { groupInbox, needsYou } from "../pages/Inbox.tsx";

const t = (id: string, over: Partial<ThreadSummary> = {}): ThreadSummary => ({
  id,
  title: id,
  status: "active",
  machine: "vm",
  agent: "claude-code",
  posts: 1,
  open_questions: 0,
  updated_at: 0,
  kind: "post",
  ...over,
});

describe("needsYou", () => {
  it("is true for open questions or work ready to review, and false otherwise", () => {
    expect(needsYou(t("a", { open_questions: 1 }))).toBe(true);
    expect(needsYou(t("b", { status: "ready" }))).toBe(true);
    expect(needsYou(t("c"))).toBe(false);
    expect(needsYou(t("d", { status: "approved" }))).toBe(false);
    expect(needsYou(t("e", { status: "changes_requested" }))).toBe(false);
  });
});

describe("groupInbox", () => {
  it("splits the threads and keeps their order in both groups", () => {
    const g = groupInbox([t("1"), t("2", { open_questions: 2 }), t("3", { status: "approved" }), t("4", { status: "ready" })]);
    expect(g.needsYou.map((x) => x.id)).toEqual(["2", "4"]);
    expect(g.rest.map((x) => x.id)).toEqual(["1", "3"]);
  });

  it("returns two empty groups for an empty inbox", () => {
    expect(groupInbox([])).toEqual({ needsYou: [], rest: [] });
  });
});
