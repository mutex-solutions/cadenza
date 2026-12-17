import { describe, expect, it } from "vitest";
import type { ReplyView } from "@cadenza/app-transport/api";
import { replyLabel } from "./replyText";

describe("replyLabel", () => {
  const r = (extra: Partial<ReplyView>) => ({ id: "r", thread: "t", created_at: 0, delivered: false, kind: "note", ...extra }) as ReplyView;
  it("says what kind of reply it was", () => {
    expect(replyLabel(r({ kind: "answer", choice: "Yes" }))).toBe("Answer: Yes");
    expect(replyLabel(r({ kind: "answer" }))).toBe("Answer");
    expect(replyLabel(r({ kind: "answer", verdict: "approve" }))).toBe("Approved");
    expect(replyLabel(r({ kind: "answer", verdict: "request_changes", text: "no" }))).toBe("Asked for changes");
    expect(replyLabel(r({ kind: "verdict", verdict: "approve" }))).toBe("Approved");
    expect(replyLabel(r({ kind: "verdict", verdict: "request_changes" }))).toBe("Asked for changes");
    expect(replyLabel(r({ kind: "comment" }))).toBe("Pinned comment");
    expect(replyLabel(r({ kind: "sketch" }))).toBe("Sketch");
    expect(replyLabel(r({ kind: "note" }))).toBe("Note");
  });
});
