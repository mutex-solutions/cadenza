import { describe, expect, it } from "vitest";
import type { AccessRequest } from "@cadenza/app-transport/api";
import { libItem } from "../test/library.ts";
import { rowAccessibleLabel, rowStatus, type RowStatus } from "./status.ts";

const req = (artifact: string, status = "open"): AccessRequest => ({
  id: "r1",
  artifact_id: artifact,
  session_id: "s9",
  machine_id: "m1",
  wants: "read",
  status,
  created_at: 0,
  expires_at: 0,
});

const LONG = { id: "o_long", handle: "long", name: "Long" };

describe("rowStatus", () => {
  it.each<[string, Parameters<typeof libItem>[1], boolean, AccessRequest[] | undefined, RowStatus]>([
    ["question, named", { open_questions: 1 }, true, undefined, { text: "Claude Code asks a question", needsYou: true, tone: "ask" }],
    ["question, under a session", { open_questions: 2 }, false, undefined, { text: "Asks a question", needsYou: true, tone: "ask" }],
    [
      "approval",
      { status: "ready", needs_you: true, agent: "codex" },
      true,
      undefined,
      { text: "Codex wants your OK", needsYou: true, tone: "ask" },
    ],
    ["approval, short", { status: "ready", needs_you: true }, false, undefined, { text: "Wants your OK", needsYou: true, tone: "ask" }],
    ["ready, not asked", { status: "ready" }, true, undefined, { text: "Ready to review", needsYou: false, tone: "plain" }],
    [
      "question to who can edit somebody else's",
      { author: "shared", role: "edit", from: LONG, open_questions: 1 },
      true,
      undefined,
      { text: "Claude Code asks a question", needsYou: true, tone: "ask" },
    ],
    [
      "question where you can only view",
      { author: "shared", role: "view", from: LONG, open_questions: 1 },
      true,
      undefined,
      { text: "", needsYou: false, tone: "plain" },
    ],
    ["access request", {}, false, [req("a1")], { text: "Codex wants to read", needsYou: true, tone: "read" }],
    ["decided request: open rows say nothing", {}, false, [req("a1", "allowed")], { text: "", needsYou: false, tone: "plain" }],
    ["other artifact's request", {}, false, [req("a2")], { text: "", needsYou: false, tone: "plain" }],
    ["approved", { status: "approved" }, false, undefined, { text: "Approved", needsYou: false, tone: "done" }],
    ["your own upload", { author: "yours" }, false, undefined, { text: "", needsYou: false, tone: "plain" }],
    ["your own, approved", { author: "yours", status: "approved" }, false, undefined, { text: "Approved", needsYou: false, tone: "done" }],
  ])("%s", (_name, over, showAgent, reqs, want) => {
    expect(
      rowStatus(libItem("a1", over), { showAgent, accessRequests: reqs, agentOfSession: (s) => (s === "s9" ? "codex" : undefined) }),
    ).toEqual(want);
  });
  it("says an agent wants to read when the session is unknown", () => {
    expect(rowStatus(libItem("a1"), { showAgent: true, accessRequests: [req("a1")] }).text).toBe("An agent wants to read");
  });
});

describe("rowAccessibleLabel", () => {
  const plain: RowStatus = { text: "Working", needsYou: false, tone: "plain" };
  it.each<[number, string]>([
    [1_000, "Artifact a, Plan, Working, now"],
    [1_000 + 2 * 3600_000, "Artifact a, Plan, Working, 2 h ago"],
    [1_000 + 30 * 86400_000, "Artifact a, Plan, Working, 1970-01-01"],
  ])("at %d → %s", (now, want) => {
    expect(rowAccessibleLabel(libItem("a", { template: "plan" }), plain, now)).toBe(want);
  });
  it("leaves out an empty status, and a kind the row doesn't know", () => {
    expect(rowAccessibleLabel(libItem("a"), { text: "", needsYou: false, tone: "plain" }, 1_000)).toBe("Artifact a, now");
  });
  it("reads a file by its type", () => {
    const files = { count: 1, ext: "png", type: "image/png", size: 2048 };
    expect(rowAccessibleLabel(libItem("a", { files }), { text: "", needsYou: false, tone: "plain" }, 1_000)).toBe(
      "Artifact a, PNG · 2.0 KB, now",
    );
  });
});
