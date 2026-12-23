import { describe, expect, it } from "vitest";
import type { Grant, Machine, Session } from "@cadenza/app-transport/api";
import { levelTitle, narrowingNote } from "./levels.ts";
import {
  codeComplete,
  machineLine,
  machineOnline,
  muteFor,
  normalizeCode,
  loginCommands,
  pairFromLink,
  sessionLine,
  sessionLabel,
  sessionsOn,
  shortPath,
} from "./machines.ts";
import { grantedArtifacts, groupGrants, muteName, requestLine, subjectName } from "./permissions.ts";

const NOW = 10_000_000_000;
const machine = (id: string, name: string, extra: Partial<Machine> = {}): Machine => ({
  id,
  name,
  created_at: NOW - 1e6,
  last_seen_at: NOW - 5 * 60_000,
  sessions: 0,
  ...extra,
});
const session = (id: string, machineId: string, extra: Partial<Session> = {}): Session => ({
  id,
  machine_id: machineId,
  machine: machineId,
  agent: "claude-code",
  repo: "github.com/acme/shop",
  created_at: NOW - 1e6,
  last_used_at: NOW - 60_000,
  ...extra,
});
const grant = (id: string, artifact: string, scope: string, subject: string, created: number, origin = "direct"): Grant => ({
  id,
  artifact_id: artifact,
  scope,
  subject_id: subject,
  origin,
  created_at: created,
});

describe("levels", () => {
  it("names each level and falls back to the default", () => {
    expect(levelTitle(1)).toBe("Own work");
    expect(levelTitle(4)).toBe("Everything");
    expect(levelTitle(9)).toBe("Same computer");
  });

  it("notes what stays readable only when narrowing", () => {
    expect(narrowingNote(3, 1, 3)).toBe("3 artifacts are still readable through permissions you gave.");
    expect(narrowingNote(3, 1, 1)).toBe("1 artifact is still readable through permissions you gave.");
    expect(narrowingNote(1, 3, 3)).toBeNull();
    expect(narrowingNote(3, 1, 0)).toBeNull();
  });
});

describe("pairing codes", () => {
  it("accepts any case, with or without the dash", () => {
    expect(normalizeCode("kq74xm")).toBe("KQ7-4XM");
    expect(normalizeCode(" kq7-4xm ")).toBe("KQ7-4XM");
    expect(normalizeCode("kq7")).toBe("KQ7");
    expect(codeComplete("kq7 4xm")).toBe(true);
    expect(codeComplete("kq7-4x")).toBe(false);
  });

  it("reads the code and name from the login link", () => {
    expect(pairFromLink("?pair=kq7-4xm&name=vm-03")).toEqual({ code: "KQ7-4XM", name: "vm-03" });
    expect(pairFromLink("")).toEqual({ code: "", name: "" });
  });

  it("gives the login command with this source's address", () => {
    expect(loginCommands("https://cadenza.mutex.solutions/")).toEqual([{ command: "cadenza login cadenza.mutex.solutions", where: "" }]);
    expect(loginCommands("http://192.168.1.20:24817")).toEqual([{ command: "cadenza login http://192.168.1.20:24817", where: "" }]);
    expect(
      loginCommands("http://localhost:24817", [
        { kind: "lan", url: "http://192.168.1.20:24817" },
        { kind: "mdns", url: "http://studio.local:24817" },
        { kind: "this_computer", url: "http://localhost:24817" },
      ]),
    ).toEqual([
      { command: "cadenza login http://localhost:24817", where: "On this computer" },
      { command: "cadenza login http://192.168.1.20:24817", where: "On another computer" },
      { command: "cadenza login http://studio.local:24817", where: "On another computer" },
    ]);
    expect(loginCommands("not a url")).toEqual([]);
  });
});

describe("machines and sessions", () => {
  it("cuts long paths to their last two folders", () => {
    expect(shortPath("/srv/api")).toBe("/srv/api");
    expect(shortPath("/home/someone/projects/cadenza/web/", 20)).toBe("…/cadenza/web");
  });

  it("describes a machine", () => {
    expect(machineLine(machine("m1", "vm0"), 2, NOW)).toBe("2 sessions · offline, seen 5 min ago");
    expect(machineLine(machine("m1", "vm0", { last_seen_at: NOW }), 1, NOW)).toBe("1 session · online");
    expect(machineOnline(machine("m1", "vm0", { last_seen_at: NOW - 60_000 }), NOW)).toBe(true);
    expect(machineOnline(machine("m1", "vm0", { last_seen_at: 0 }), NOW)).toBe(false);
    expect(machineLine(machine("m1", "vm0", { last_seen_at: 0 }), 0, NOW)).toBe("0 sessions · never seen");
  });

  it("lists a machine's sessions, most recently used first", () => {
    const ss = [session("s1", "m1", { last_used_at: 1 }), session("s2", "m2"), session("s3", "m1", { last_used_at: 5 })];
    expect(sessionsOn("m1", ss).map((s) => s.id)).toEqual(["s3", "s1"]);
  });

  it("names a session by agent and where it works", () => {
    expect(sessionLabel(session("s1", "m1"))).toBe("Claude Code in shop");
    expect(sessionLabel(session("s1", "m1", { repo: "https://github.com/acme/shop-web.git" }))).toBe("Claude Code in shop-web");
    expect(sessionLabel(session("s1", "m1", { repo: undefined, cwd: undefined, agent: "codex" }))).toBe("Codex");
    expect(sessionLine(session("s1", "m1"), NOW)).toBe("active 1 min ago");
    expect(sessionLine(session("s1", "m1", { last_used_at: 0 }), NOW)).toMatch(/^started /);
    expect(sessionLine(session("s1", "m1", { last_used_at: 0, created_at: NOW }), NOW)).toBe("started just now");
  });

  it("finds a mute by scope and subject", () => {
    const mutes = [{ id: "mu1", scope: "machine", subject_id: "m1", created_at: 1 }];
    expect(muteFor("machine", "m1", mutes)?.id).toBe("mu1");
    expect(muteFor("session", "m1", mutes)).toBeUndefined();
  });
});

describe("permissions", () => {
  const names = {
    titles: new Map([
      ["a1", "Checkout plan"],
      ["a2", "Brand kit"],
    ]),
    machines: [machine("m1", "vm0")],
    sessions: [session("s1", "m1")],
  };

  it("names subjects, including ones that ended", () => {
    expect(subjectName("machine", "m1", names.machines, names.sessions)).toBe("Agents on vm0");
    expect(subjectName("machine", "gone", names.machines, names.sessions)).toBe("A removed CLI");
    expect(subjectName("session", "gone", names.machines, names.sessions)).toBe("An ended session");
  });

  it("groups grants by who they are for, newest first", () => {
    const groups = groupGrants(
      [grant("g1", "a1", "machine", "m1", 1), grant("g2", "a2", "session", "s1", 3, "request"), grant("g3", "a2", "machine", "m1", 2)],
      names,
    );
    expect(groups.map((g) => g.who)).toEqual(["Claude Code · s1 on m1", "Agents on vm0"]);
    expect(groups[1]!.rows.map((r) => r.title)).toEqual(["Brand kit", "Checkout plan"]);
    expect(groups[0]!.rows[0]!.how).toBe("Allowed once");
    expect(groups[1]!.rows[0]!.how).toBe("Given by you");
  });

  it("keeps two sessions of one agent in one project apart", () => {
    const two = { ...names, sessions: [session("s_5yty1", "m1"), session("s_35e41", "m1")] };
    const groups = groupGrants([grant("g1", "a1", "session", "s_5yty1", 2), grant("g2", "a2", "session", "s_35e41", 1)], two);
    expect(groups.map((g) => g.who)).toEqual(["Claude Code · 5yty on m1", "Claude Code · 35e4 on m1"]);
    expect(muteName({ id: "mu", scope: "session", subject_id: "s_35e41", created_at: 1 }, two)).toBe("Claude Code · 35e4 on m1");
  });

  it("counts each artifact once", () => {
    expect(grantedArtifacts([grant("g1", "a1", "machine", "m1", 1), grant("g2", "a1", "session", "s1", 2)])).toBe(1);
  });

  it("describes requests and mutes", () => {
    const r = { id: "r1", artifact_id: "a9", session_id: "s1", machine_id: "m1", status: "open", created_at: 1, expires_at: 2 };
    expect(requestLine(r, names)).toBe("Claude Code · s1 on m1 wants to read “Untitled artifact”");
    expect(muteName({ id: "mu", scope: "machine", subject_id: "m1", created_at: 1 }, names)).toBe("vm0");
  });
});
