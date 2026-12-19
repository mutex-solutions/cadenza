import { describe, expect, it } from "vitest";
import type { SharedItem } from "@cadenza/app-transport/api";
import { shareAnswerLine, shareEvent, shareRequests } from "./requests.ts";

const item = (x: Partial<SharedItem> = {}): SharedItem => ({
  id: "c",
  from: { id: "o", handle: "mai", name: "Mai", server: "x" },
  state: "request",
  kind: "post",
  created_at: 0,
  updated_at: 0,
  ...x,
});

describe("share requests", () => {
  it("keep only what waits for an answer, newest first", () => {
    const got = shareRequests([
      item({ id: "old", created_at: 1 }),
      item({ id: "done", state: "accepted", created_at: 3 }),
      item({ id: "new", created_at: 2 }),
    ]);
    expect(got.map((i) => i.id)).toEqual(["new", "old"]);
  });
  it("reload on share events only", () => {
    expect(shareEvent("share.requested")).toBe(true);
    expect(shareEvent("share.decided")).toBe(true);
    expect(shareEvent("copy.shared")).toBe(true);
    expect(shareEvent("thread.updated")).toBe(false);
  });
  it("say what an answer did, never that the sender is told of a decline", () => {
    expect(shareAnswerLine(item({ title: "Plan" }), "once")).toBe("Accepted “Plan”");
    expect(shareAnswerLine(item(), "once")).toBe("Accepted");
    expect(shareAnswerLine(item(), "always")).toBe("Mai can now share with you directly");
    expect(shareAnswerLine(item(), "decline")).toBe("Declined. Mai isn't told");
    expect(shareAnswerLine(item(), "block")).toBe("Blocked Mai and reported them. They can't send to you again");
  });
});
