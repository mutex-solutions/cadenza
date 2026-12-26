import { describe, expect, it } from "vitest";
import type { PublishRequest, SharedItem } from "@cadenza/app-transport/api";
import { publishDecision, publishPages, publishScope, shareAnswerLine, shareEvent, shareRequests } from "./requests.ts";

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
    expect(shareEvent("shared.changed")).toBe(true);
    expect(shareEvent("copy.taken_back")).toBe(true);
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

describe("an agent's publish or send request", () => {
  const ask = (x: Partial<PublishRequest> = {}): PublishRequest => ({
    id: "pr1",
    artifact_id: "t_1",
    session_id: "s",
    machine_id: "m",
    agent: "claude-code",
    dest: "person",
    to: "@bao",
    status: "open",
    created_at: 0,
    ...x,
  });

  it("names the version and says Once or Keeps up to date", () => {
    expect(publishScope(ask({ version: 2 }))).toBe("Version 2 · Once");
    expect(publishScope(ask({ version: 3, sync: true }))).toBe("Version 3 · Keeps up to date");
    // Questions between the versions have no number of their own.
    expect(publishScope(ask({ version: 4, number: 2 }))).toBe("Version 2 · Once");
  });

  it("names no version when a server before v0.3.5 sent none", () => {
    expect(publishScope(ask())).toBe("Latest version · Once");
    expect(publishScope(ask({ sync: true }))).toBe("Latest version · Keeps up to date");
  });

  it("says that every page goes out, only for a version with several pages", () => {
    expect(publishPages(ask({ version: 2, pages: 5 }))).toBe("All 5 pages are shared, also folded parts.");
    expect(publishPages(ask({ version: 2, pages: 1 }))).toBe("");
    // No pages, or an older server that doesn't count them.
    expect(publishPages(ask({ version: 2 }))).toBe("");
  });

  it("an allow names the version shown; a no needs none", () => {
    expect(publishDecision(ask({ version: 2 }), "allow")).toEqual({ decision: "allow", version: 2 });
    expect(publishDecision(ask({ version: 2 }), "deny")).toEqual({ decision: "deny" });
    expect(publishDecision(ask(), "allow")).toEqual({ decision: "allow" });
  });
});
