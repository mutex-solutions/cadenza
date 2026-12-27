import { describe, expect, it } from "vitest";
import { accessLine, copyWaitLine, mergeStrip, newNoteLine, noteWords, oldDraftLine, versionLine } from "./noteWords.ts";

const access = (rule: string, readers: number, more: object = {}) => ({ rule, hidden: false, readers, ...more });

it("says of a new note what will be true of it", () => {
  expect(newNoteLine(true, 4)).toBe("Only you");
  expect(newNoteLine(false)).toBe("Agents will see the title");
  expect(newNoteLine(false, 3)).toBe("Agents will see the title");
  expect(newNoteLine(false, 4)).toBe("All my agents");
});

it("names the agents in the line under New notes", () => {
  expect(noteWords.seeTitleHint).toBe("At the access level Everything, agents can read it too.");
});

describe("accessLine", () => {
  it("says a new note without a version is only yours", () => {
    expect(accessLine(undefined)).toBe("Only you");
  });

  it("says who can read, the widest first", () => {
    expect(accessLine(access("owner", 0, { hidden: true }))).toBe("Only you");
    expect(accessLine(access("owner", 0))).toBe("Agents see the title");
    expect(accessLine(access("follow", 0))).toBe("Agents see the title");
    expect(accessLine(access("follow", 3))).toBe("All my agents");
    expect(accessLine(access("agents", 2))).toBe("All my agents");
    expect(accessLine(access("machine", 2))).toBe("Some agents can read this");
    expect(accessLine(access("follow", 1, { grants: [{}] }))).toBe("Some agents can read this");
    expect(accessLine(access("owner", 1, { editors: [{ agent: "codex" }] }))).toBe("Codex can edit");
    expect(accessLine(access("owner", 2, { editors: [{ agent: "codex" }, { agent: "claude" }, { agent: "codex" }] }))).toBe(
      "Codex and 1 more can edit",
    );
    expect(accessLine(access("owner", 0, { editors: [{ agent: "codex", ended: true }] }))).toBe("Agents see the title");
    expect(accessLine(access("owner", 0, { hidden: true }), { publicLink: true })).toBe("Published");
  });

  it("says no agent sees an unpublished note", () => {
    expect(accessLine(access("agents", 2, { unpublished: true, all_agents: true }))).toBe("Hidden from agents");
    expect(accessLine(access("owner", 0, { unpublished: true }))).toBe("Hidden from agents");
  });
});

it("names who made the other text in the strip", () => {
  expect(mergeStrip({ kind: "agent", agent: "codex" }, 8)).toEqual({
    text: "Codex changed lines you were writing. Yours were kept.",
    action: "Show version 8",
    version: 8,
  });
  expect(mergeStrip({ kind: "agent" }, 8).text).toBe("An agent changed lines you were writing. Yours were kept.");
  expect(mergeStrip({ kind: "person" }, 9, "Mai").text).toBe("Mai changed lines you were writing. Yours were kept.");
  expect(mergeStrip({ kind: "human" }, 9)).toEqual({ text: "Also changed on another device.", action: "Show version 9", version: 9 });
});

it("writes a version as its number and who made it", () => {
  expect(versionLine(7)).toBe("v7 · you");
  expect(versionLine(9, { kind: "person" }, "Mai")).toBe("v9 · Mai");
  expect(versionLine(7, { kind: "human" })).toBe("v7 · you");
  expect(versionLine(8, { kind: "agent", agent: "codex", machine: "vm-03" })).toBe("v8 · Codex on vm-03");
});

it("dates an earlier draft by its day, with the year when it is another one", () => {
  const now = new Date(2026, 11, 25).getTime();
  expect(oldDraftLine(new Date(2026, 11, 24, 10).getTime(), now)).toBe("Changes from 24 Dec that agents haven't seen.");
  expect(oldDraftLine(new Date(2025, 2, 3).getTime(), now)).toBe("Changes from 3 Mar 2025 that agents haven't seen.");
});

it("says a link is up to date only when the server says so, and offers Update now until then", () => {
  expect(copyWaitLine({ waits_until: 2000 }, 1000)).toEqual({
    text: "Published · updates 10 min after the last change",
    updateNow: true,
  });
  const late = { text: "Published · not up to date yet", updateNow: true };
  expect(copyWaitLine({ waits_until: 500 }, 1000)).toEqual(late);
  expect(copyWaitLine({ behind: 1 }, 1000)).toEqual(late);
  expect(copyWaitLine({ behind: 1, state: "unconfirmed" }, 1000)).toEqual({ text: "Published · not confirmed", updateNow: false });
  expect(copyWaitLine({}, 1000)).toEqual({ text: "Published · up to date", updateNow: false });
});

it("does not mistake zero recent sessions for a private note", () => {
  expect(accessLine(access("follow", 0, { all_agents: true }))).toBe("All my agents");
  expect(accessLine(access("agents", 0))).toBe("All my agents");
  expect(accessLine(access("machine", 0))).toBe("Some agents can read this");
  expect(accessLine(access("owner", 0, { grants: [{}] }))).toBe("Some agents can read this");
});
