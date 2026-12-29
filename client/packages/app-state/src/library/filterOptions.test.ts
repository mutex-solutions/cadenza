import { describe, expect, it } from "vitest";
import { agentOptions, chooseWho, knowsAgents, toggleAlso, turnedOff } from "./filterOptions.ts";
import { NO_FILTERS, type LibraryFilters } from "./filters.ts";

const f = (over: Partial<LibraryFilters>): LibraryFilters => ({ ...NO_FILTERS, ...over });

describe("the last choice wins, and says what it turned off", () => {
  it.each<[Partial<LibraryFilters>, (x: LibraryFilters) => LibraryFilters, string]>([
    [{ also: ["public"] }, (x) => toggleAlso(x, "only_you"), "Public is off."],
    [
      { who: "shared", also: ["public", "readable"] },
      (x) => toggleAlso(x, "only_you"),
      "Agents can read, Public and Shared with you are off.",
    ],
    [{ also: ["public", "readable"] }, (x) => toggleAlso(x, "only_you"), "Agents can read and Public are off."],
    [{ also: ["only_you"] }, (x) => toggleAlso(x, "public"), "Only you is off."],
    [{ also: ["only_you"] }, (x) => chooseWho(x, "shared"), "Only you is off."],
    [{ also: ["only_you"] }, (x) => toggleAlso(x, "archived"), ""],
    [{ also: ["only_you"] }, (x) => toggleAlso(x, "only_you"), ""],
    [{ also: ["readable"] }, (x) => toggleAlso(x, "public"), ""],
    [{ agent: "codex" }, (x) => toggleAlso(x, "only_you"), ""],
    [{ who: "shared" }, (x) => chooseWho(x, "all", "codex"), ""],
    [{ who: "shared", also: ["public"] }, () => NO_FILTERS, ""],
  ])("%o", (before, choose, want) => {
    expect(turnedOff(f(before), choose(f(before)))).toBe(want);
  });
});

describe("the agents to choose from", () => {
  it("are those of every server, by name, once there are two", () => {
    const counts = [{ agents: ["codex", "zebra-bot"] }, undefined, {}, { agents: ["claude-code", "codex"] }];
    expect(agentOptions(counts, "").map((a) => a.label)).toEqual(["Claude Code", "Codex", "zebra-bot"]);
    expect(agentOptions([{ agents: ["codex", "claude-code"] }], "").map((a) => a.id)).toEqual(["claude-code", "codex"]);
    expect(agentOptions([{ agents: ["codex"] }, { agents: ["codex"] }], "")).toEqual([]);
  });

  it("distinguish agent IDs with the same name, even across servers", () => {
    expect(agentOptions([{ agents: ["claude", "codex"] }, { agents: ["claude-code"] }], "")).toEqual([
      { id: "claude", label: "Claude Code (claude)" },
      { id: "claude-code", label: "Claude Code (claude-code)" },
      { id: "codex", label: "Codex" },
    ]);
  });

  it("keep the chosen one when its last artifact is gone", () => {
    expect(agentOptions([{ agents: ["codex"] }], "gemini").map((a) => a.id)).toEqual(["codex", "gemini"]);
  });

  it("are known to a server that names them, also when it has none", () => {
    expect([knowsAgents([{}, undefined]), knowsAgents([{}, { agents: [] }])]).toEqual([false, true]);
  });
});
