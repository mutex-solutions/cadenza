import type { Machine, Session } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { requestLine, groupGrants } from "../settings/permissions.ts";
import { decisionMessage, grantAgain, type Names } from "./access.ts";
import { answerWords, commentState, notPickedUp } from "./wording.ts";
import {
  agentOn,
  canSwitchEditing,
  commentRecipient,
  correctionRecipient,
  grantRole,
  madeByAgent,
  madeByPerson,
  makerRow,
  recipient,
  settingEditors,
  stillEditsLine,
  stillReadsLine,
  surelyOut,
  versionBy,
  wantsEdit,
} from "./editing.ts";

const machine = (id: string, name: string): Machine => ({ id, name, created_at: 0, last_seen_at: 0, sessions: 1 });
const session = (id: string, agent: string, n: number): Session => ({
  id,
  agent,
  machine_id: `m_${n}`,
  machine: `vm-0${n}`,
  created_at: 0,
  last_used_at: 0,
});
const names: Names = {
  machines: [machine("m_1", "vm-01"), machine("m_3", "vm-03")],
  sessions: [
    session("s_maker", "claude-code", 1),
    session("s_near", "gemini", 1),
    session("s_codex", "codex", 3),
    session("s_other", "codex", 3),
  ],
};
const maker = { session_id: "s_maker", agent: "claude-code", machine: "vm-01", ended: false };
const codex = { session_id: "s_codex", agent: "codex", machine: "vm-03" };
const edits = (subject_id: string, can_edit = true) => ({ scope: "session", subject_id, can_edit });
const access = (extra: object = {}) => ({ rule: "follow", hidden: false, grants: [] as ReturnType<typeof edits>[], maker, ...extra });
const theirs = { kind: "post", agent: "claude-code", machine: "vm-01" };
const request = {
  id: "ar_1",
  artifact_id: "t1",
  session_id: "s_codex",
  machine_id: "m_3",
  status: "open",
  created_at: 0,
  expires_at: 1,
  wants: "edit",
};
const read = { ...request, wants: "read" };

describe("a request to edit", () => {
  it("is one only when the server says so", () => {
    const { wants: _, ...old } = request;
    expect([request, read, old].map(wantsEdit)).toEqual([true, false, false]);
  });

  it("is called that in Settings", () => {
    const words = { ...names, titles: new Map([["t1", "Plan"]]) };
    expect(requestLine(request, words)).toBe("Codex · code on vm-03 wants to edit “Plan”");
  });

  it("says what was allowed", () => {
    expect(decisionMessage("allow-edit", request, names)).toBe("Codex · code can edit it");
    expect(decisionMessage("allow-session", request, names)).toBe("Codex · code can view it, not edit it");
    expect(decisionMessage("allow-session", read, names)).toBe("Codex · code can read it");
  });
});

describe("who can edit", () => {
  it("names the agent that made it first, and says when its session is over", () => {
    expect(makerRow(access())).toEqual({ who: "Claude Code on vm-01", what: "made it · can edit" });
    expect(makerRow({ maker: { ...maker, ended: true } })?.what).toBe("made it · session ended");
    expect(makerRow({})).toBeUndefined();
  });

  it("tells Can edit from Can view, and switches only one session's permission on work agents can add to", () => {
    expect([grantRole(edits("s_codex")), grantRole(edits("s_codex", false))]).toEqual(["Can edit", "Can view"]);
    expect(canSwitchEditing(edits("s_codex", false), { kind: "canvas" })).toBe(true);
    expect(canSwitchEditing({ ...edits("m_3", false), scope: "machine" }, { kind: "canvas" })).toBe(false);
    expect(canSwitchEditing({ scope: "session", subject_id: "s_codex" }, { kind: "canvas" })).toBe(false); // older server
    expect(canSwitchEditing(edits("s_codex"), { kind: "upload" })).toBe(false);
    expect(canSwitchEditing(edits("s_codex"), { kind: "post", origin: {} })).toBe(false);
  });

  it("gives a removed permission again with editing, and sends an older server nothing it doesn't know", () => {
    const grant = { artifact_id: "t1", scope: "session", subject_id: "s_codex" };
    expect(grantAgain({ ...grant, can_edit: true })).toEqual({ ...grant, can_edit: true });
    expect(grantAgain({ ...grant, can_edit: false })).toEqual(grant);
  });

  it("shows in the list of all permissions", () => {
    const g = { id: "g1", artifact_id: "t1", origin: "request", created_at: 1 };
    const rows = groupGrants([{ ...g, ...edits("s_codex") }], { ...names, titles: new Map() })[0]?.rows;
    expect(rows?.[0]?.how).toBe("Can edit · Allowed once");
  });

  const all = "Codex can still read this (All my agents).";
  const near = "Codex can still read this (Agents on vm-03).";
  it.each([
    ["the level is this computer's and the artifact is another's", access(), 2, undefined],
    ["the level opens agents' work", access(), 3, all],
    ["the level opens agents' work, on a canvas", access({ maker: undefined }), 3, undefined],
    ["the level opens everything", access({ maker: undefined }), 4, all],
    ["it is hidden from the level", access({ hidden: true }), 4, undefined],
    ["its own rule opens it, hidden or not", access({ rule: "agents", hidden: true }), 1, all],
    ["its own rule opens that computer", access({ rule: "machine", machine_id: "m_3" }), 1, near],
    ["its own rule opens another computer", access({ rule: "machine", machine_id: "m_1" }), 4, undefined],
    ["only you", access({ rule: "owner" }), 4, undefined],
    ["its computer is allowed", access({ rule: "owner", grants: [{ scope: "machine", subject_id: "m_3" }] }), 1, near],
  ])("says after Remove whether it can still read: %s", (_, a, level, line) => {
    expect(stillReadsLine("s_codex", a, level, names)).toBe(line);
  });

  it("counts the maker's computer for the level, also after the maker's session is over", () => {
    const line = "Gemini can still read this (Agents on vm-01).";
    expect(stillReadsLine("s_near", access(), 2, names)).toBe(line);
    expect(stillReadsLine("s_near", access({ maker: { ...maker, session_id: "s_old" } }), 2, names)).toBe(line);
    expect(stillReadsLine("s_gone", access(), 4, names)).toBeUndefined();
  });
});

describe("saying after Remove that a session can't read any more", () => {
  it.each([
    ["the level is known and keeps it out", access(), 1, "s_codex", true],
    ["the level is not known", access(), undefined, "s_codex", false],
    ["the level doesn't matter", access({ rule: "owner" }), undefined, "s_codex", true],
    ["it is hidden from the level", access({ hidden: true }), undefined, "s_codex", true],
    ["all your agents can, whatever the level", access({ rule: "agents" }), undefined, "s_codex", false],
    ["the level opens it", access(), 3, "s_codex", false],
    ["the server doesn't say who made it", access({ maker: undefined }), 3, "s_codex", false],
    ["the session is not known", access({ rule: "owner" }), 1, "s_gone", false],
  ])("%s", (_, a, level, id, sure) => {
    expect(surelyOut(id, a, level, names)).toBe(sure);
  });
});

describe("who edits by the setting", () => {
  const editors = [
    { ...maker, by: "maker" },
    { ...codex, by: "setting" },
    { session_id: "s_near", agent: "gemini", machine: "vm-01", by: "grant" },
    { session_id: "s_over", agent: "codex", machine: "vm-03", by: "setting", ended: true },
  ];
  it("lists only the sessions the setting lets edit", () => {
    expect(settingEditors({ editors })).toEqual([
      { session_id: "s_codex", who: "Codex on vm-03", what: "can edit · agents edit each other's work" },
    ]);
    expect(settingEditors({})).toEqual([]);
  });
  it("says after Remove when the session still edits, and nothing otherwise", () => {
    expect(stillEditsLine("s_codex", { editors })).toBe(
      "Codex can still edit this: Settings lets your agents edit each other's work. Give it access as Can view to stop that.",
    );
    for (const id of ["s_near", "s_over", "s_maker", "s_none", undefined]) expect(stillEditsLine(id, { editors })).toBeUndefined();
    expect(stillEditsLine("s_codex", {})).toBeUndefined();
  });
});

describe("who made a version", () => {
  const posts = [
    { id: "p1", made_by: { kind: "agent" } },
    { id: "ask", question_only: true, made_by: { kind: "agent", ...codex } },
    { id: "p2", made_by: { kind: "agent", ...codex } },
    { id: "p3", made_by: { kind: "owner" } },
    { id: "p4" },
  ];
  it.each([
    ["p1", "By Claude Code on vm-01"], // from before names were kept
    ["p2", "By Codex on vm-03"],
    ["p3", "By you"],
    ["p4", undefined], // an older server
    ["ask", undefined],
  ])("%s: %s", (id, line) => {
    expect(versionBy(posts, id, theirs)).toBe(line);
  });

  it("isn't said of your own work with one version", () => {
    expect(versionBy([posts[3]!], "p3", theirs)).toBeUndefined();
  });

  it("knows an agent's version of a canvas", () => {
    expect([posts[2], posts[3], posts[4], undefined].map(madeByAgent)).toEqual([true, false, false, false]);
  });

  it("leaves the computer out when it isn't known", () => {
    expect(agentOn({ agent: "codex" })).toBe("Codex");
  });
});

describe("who gets what you write", () => {
  const near = { session_id: "s_near", agent: "gemini", machine: "vm-01" };
  const can = (...editors: (typeof maker | typeof codex)[]) => ({ editors });
  it("is the agent that asked, while it can edit", () => {
    const goes = { line: "Goes to Codex on vm-03", machine: "vm-03", session_id: "s_codex", blocked: false, choices: [] };
    expect(recipient(codex, can(codex))).toEqual(goes);
    expect([recipient(codex, undefined), recipient(codex, {})]).toEqual([goes, goes]); // not loaded, or a server without the list
    expect(recipient(maker, can(maker))?.line).toBe("Goes to Claude Code on vm-01");
  });

  it("offers the others that can edit once it is gone or may not edit any more", () => {
    const choices = [
      { session_id: "s_maker", label: "Claude Code on vm-01", machine: "vm-01" },
      { session_id: "s_near", label: "Gemini on vm-01", machine: "vm-01" },
    ];
    const a = can(maker, near, { ...codex, session_id: "s_over", ended: true });
    expect(recipient({ ...codex, ended: true }, a)).toEqual({
      line: "Codex on vm-03's session has ended. Send to:",
      blocked: true,
      choices,
    });
    expect(recipient(codex, a)).toEqual({
      line: "Codex on vm-03 can't edit this any more. Send to:",
      blocked: true,
      choices,
    });
  });

  it("tells two sessions of one agent on one computer apart", () => {
    const a = can(maker, codex, { ...codex, session_id: "s_other" });
    const labels = recipient({ ...codex, session_id: "s_old", ended: true }, a)?.choices.map((c) => c.label);
    expect(labels).toEqual(["Claude Code on vm-01", "Codex on vm-03 · code", "Codex on vm-03 · othe"]);
  });

  it("is nobody, and says so, when no agent can edit: never another one silently", () => {
    for (const a of [can({ ...maker, ended: true }), can()])
      expect(recipient({ ...codex, ended: true }, a)).toEqual({
        line: "Codex on vm-03's session has ended. No other agent can edit this, so there's no one to send it to.",
        blocked: true,
        choices: [],
      });
    // Who else can is not known yet.
    expect(recipient({ ...codex, ended: true }, undefined)).toEqual({
      line: "Codex on vm-03's session has ended.",
      blocked: true,
      choices: [],
    });
  });

  it("says nothing on an older server", () => {
    expect(recipient(undefined, can(maker))).toBeUndefined();
    expect(recipient({ agent: "codex" }, can(maker))).toBeUndefined();
  });

  it("is still known to be gone without its name", () => {
    expect(recipient({ session_id: "s_old", ended: true }, can(maker))).toMatchObject({
      line: "That agent's session has ended. Send to:",
      blocked: true,
    });
    expect(recipient({ session_id: "s_old" }, can(maker))).toMatchObject({
      line: "That agent can't edit this any more. Send to:",
      blocked: true,
    });
  });

  it("offers nobody else for a correction", () => {
    expect(correctionRecipient(codex, can(maker, codex))?.line).toBe("Goes to Codex on vm-03");
    expect(correctionRecipient(codex, can(maker))).toEqual({
      line: "Codex on vm-03 can't edit this any more. It can't get a new answer. Add a comment instead.",
      blocked: true,
      choices: [],
    });
    expect(correctionRecipient(undefined, can(maker))).toBeUndefined();
  });

  it("is, for a comment, the agent of the version, or the artifact's for yours and for one not kept", () => {
    const a = { ...can(maker, codex), maker };
    const line = (made_by: { kind: string }, on: Parameters<typeof commentRecipient>[1] = a) => commentRecipient({ made_by }, on)?.line;
    expect(line({ kind: "agent", ...codex })).toBe("Goes to Codex on vm-03");
    expect(line({ kind: "owner" })).toBe("Goes to Claude Code on vm-01");
    expect(line({ kind: "agent" })).toBe("Goes to Claude Code on vm-01");
    expect(commentRecipient({ made_by: { kind: "owner" } }, { ...can(codex), maker: { ...maker, ended: true } })).toMatchObject({
      line: "Claude Code on vm-01's session has ended. Send to:",
      blocked: true,
    });
    // On your canvas no agent stands in for one that was not kept.
    expect(commentRecipient({ made_by: { kind: "agent" } }, can(codex))).toMatchObject({
      line: "Can't tell which agent made this version. Send to:",
      blocked: true,
    });
    expect(commentRecipient({ made_by: { kind: "agent" } }, undefined)?.blocked).toBe(true); // not loaded yet
    expect(commentRecipient({}, a)).toBeUndefined(); // an older server
  });

  it("is, for a comment on what a person made without an agent, whoever shared it with you", () => {
    const mine = { made_by: { kind: "owner" } };
    expect(commentRecipient(mine, {}, "Long")).toEqual({
      toPeople: true,
      line: "Long can read your comment here.",
      blocked: false,
      choices: [],
    });
    expect(commentRecipient({ made_by: { kind: "agent" } }, {}, "Long")).toBeUndefined();
    // The owner is told that no agent made it, and can still pick one that edits it.
    expect(commentRecipient(mine, can())?.line).toBe(
      "No agent made this version. No other agent can edit this, so there's no one to send it to.",
    );
    expect(commentRecipient(mine, can(codex))).toMatchObject({ line: "No agent made this version. Send to:", blocked: true });
  });

  it("says nothing of an agent beside a comment that went to people", () => {
    expect(commentState({ delivered: false }, true)).toBe("");
    expect(commentState({ delivered: false, to: codex }, true)).toBe("Not picked up yet");
    expect(commentState({ delivered: true }, true)).toBe("Agent has it");
    expect(commentState({ delivered: false }, false)).toBe("Not picked up yet");
  });

  it("still says whether the agent has an answer, and a comment on a version nobody is known to have made", () => {
    expect(commentState({ delivered: false, question: "q_1" }, true)).toBe("Not picked up yet");
    // An older server doesn't say who made a version: then no person is taken for its maker.
    expect(
      [{ made_by: { kind: "owner" } }, { made_by: { kind: "person" } }, { made_by: { kind: "agent" } }, {}, undefined].map(madeByPerson),
    ).toEqual([true, true, false, false, false]);
  });

  it("never says that an answer waits for another session once its own has ended", () => {
    const over = "Not picked up: the agent's session has ended";
    expect(notPickedUp({ session_ended: true, to: { session_id: "s_codex", ended: true } })).toBe(over);
    expect(notPickedUp({ session_ended: true })).toBe("Not picked up yet"); // an older server gives it to the next one
    expect(answerWords.sessionEnded("Codex")).not.toMatch(/continues/);
  });
});

const old = { session_id: "s_old1", agent: "claude-code", machine: "laptop" };

describe("editing by the setting", () => {
  it("tells two sessions of one agent on one computer apart in Agent access", () => {
    const rows = settingEditors({
      editors: [
        { session_id: "s_aaaa1", agent: "codex", machine: "vm-03", by: "setting" },
        { session_id: "s_bbbb2", agent: "codex", machine: "vm-03", by: "setting" },
      ],
    });
    expect(new Set(rows.map((r) => r.who)).size).toBe(2);
  });

  it("sums up the rest when many sessions edit", () => {
    const editors = Array.from({ length: 23 }, (_, i) => ({ session_id: `s_${i}`, agent: "codex", machine: `vm-${i}`, by: "setting" }));
    const rows = settingEditors({ editors });
    expect(rows).toHaveLength(21);
    expect(rows[0]!.who).toBe("Codex on vm-0");
    expect(rows[20]!.who).toBe("3 more sessions");
    // Each of them can get an answer, and Remove says so of each.
    expect(recipient({ session_id: "s_22", agent: "codex", machine: "vm-22" }, { editors })?.blocked).toBe(false);
    expect(stillEditsLine("s_22", { editors })).toContain("can still edit this");
  });

  it("says that the agent of a version is gone when its session ended, not that it can't edit", () => {
    const access = {
      maker: { ...old, ended: true },
      editors: [
        { ...old, ended: true, by: "maker" },
        { session_id: "s_new1", agent: "claude-code", machine: "laptop", by: "setting" },
      ],
    };
    expect(commentRecipient({ made_by: { kind: "agent", ...old } }, access)?.line).toContain("Claude Code on laptop's session has ended.");
  });
});

it("a personal version of a shared drawing does not need an agent recipient", () => {
  const post = {
    made_by: { kind: "owner" },
    attachments: [
      { index: 1, file: { name: "map.excalidraw", type: "application/octet-stream", sha256: "j", size: 1, drawing: { shapes: 1 } } },
    ],
  };
  expect(commentRecipient(post, { editors: [] })).toMatchObject({ blocked: false, choices: [] });
});
