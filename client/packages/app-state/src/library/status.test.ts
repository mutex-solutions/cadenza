import { describe, expect, it } from "vitest";
import type { AccessRequest } from "@cadenza/app-transport/api";
import { libItem } from "../test/library.ts";
import { kindText, rowAccessibleLabel, rowStatus, thumbLabel, type RowStatus } from "./status.ts";

const req = (artifact: string, status = "open"): AccessRequest => ({
  id: "r1",
  artifact_id: artifact,
  session_id: "s9",
  machine_id: "m1",
  status,
  created_at: 0,
  expires_at: 0,
});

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

describe("kindText and rowAccessibleLabel", () => {
  const plain: RowStatus = { text: "Working", needsYou: false, tone: "plain" };
  it.each<[number, string]>([
    [1, "1 version"],
    [3, "3 versions"],
  ])("%d posts → %s", (posts, want) => {
    expect(kindText(libItem("a", { posts }))).toBe(want);
  });
  it.each<[string, Parameters<typeof libItem>[1], string, string]>([
    ["an upload says its file type, never versions", { kind: "upload", title: "refunds-q4.csv", posts: 1 }, "CSV", "CSV"],
    ["a replaced upload says its version", { kind: "upload", title: "brand-guide.pdf", posts: 2 }, "PDF · version 2", "PDF"],
    ["an upload with no extension", { kind: "upload", title: "notes", posts: 1 }, "File", "File"],
    ["a canvas says its version", { kind: "canvas", title: "Checkout copy rules", posts: 3 }, "Canvas · version 3", ""],
    ["a canvas taken back", { kind: "canvas", title: "Rules", posts: 3, unpublished: true }, "Canvas · unpublished", ""],
    ["a post", { kind: "post", posts: 2 }, "2 versions", ""],
  ])("%s", (_name, over, kind, thumb) => {
    expect(kindText(libItem("a", over))).toBe(kind);
    expect(thumbLabel(libItem("a", over))).toBe(thumb);
  });
  it.each<[number, string]>([
    [1_000, "Artifact a, 1 version, Working, now"],
    [1_000 + 2 * 3600_000, "Artifact a, 1 version, Working, 2 h ago"],
    [1_000 + 30 * 86400_000, "Artifact a, 1 version, Working, 1970-01-01"],
  ])("at %d → %s", (now, want) => {
    expect(rowAccessibleLabel(libItem("a"), plain, now)).toBe(want);
  });
  it("leaves out an empty status", () => {
    expect(rowAccessibleLabel(libItem("a"), { text: "", needsYou: false, tone: "plain" }, 1_000)).toBe("Artifact a, 1 version, now");
  });
});
