import { describe, expect, it } from "vitest";
import type { ReplyView } from "@cadenza/app-transport/api";
import { pinnedSpotText, replyLabel } from "./replyText";

describe("pinnedSpotText", () => {
  it("names the attachment, block, line, time and position that are set", () => {
    expect(pinnedSpotText({ attachment: 0 })).toBe("attachment 1");
    expect(pinnedSpotText({ attachment: 1, block: "fix", line: 12, side: "old" })).toBe("attachment 2 · fix · line 12 (old)");
    expect(pinnedSpotText({ attachment: 0, time_ms: 12_500 })).toBe("attachment 1 · at 12 s");
    expect(pinnedSpotText({ attachment: 0, x: 0.25, y: 0.5 })).toBe("attachment 1 · at 25%, 50%");
  });
});

describe("replyLabel", () => {
  const r = (extra: Partial<ReplyView>) => ({ id: "r", thread: "t", created_at: 0, delivered: false, kind: "note", ...extra }) as ReplyView;
  it("says what kind of reply it was", () => {
    expect(replyLabel(r({ kind: "answer", choice: "Yes" }))).toBe("Answer: Yes");
    expect(replyLabel(r({ kind: "answer" }))).toBe("Answer");
    expect(replyLabel(r({ kind: "verdict", verdict: "approve" }))).toBe("Approved");
    expect(replyLabel(r({ kind: "verdict", verdict: "request_changes" }))).toBe("Requested changes");
    expect(replyLabel(r({ kind: "comment" }))).toBe("Pinned comment");
    expect(replyLabel(r({ kind: "sketch" }))).toBe("Sketch");
    expect(replyLabel(r({ kind: "note" }))).toBe("Note");
  });
});
