import { describe, expect, it } from "vitest";
import { AGENTS_EDIT, agentsEditChangedMessage, agentsEditOf } from "./agentsEdit.ts";

describe("Edit without asking", () => {
  it("offers only their own work first, then each other's work too", () => {
    expect(AGENTS_EDIT.map((c) => [c.value, c.title])).toEqual([
      ["own", "Own work"],
      ["each_other", "Each other's work"],
    ]);
  });
  it("reads the server's choice, and nothing from a server that doesn't know it", () => {
    expect(agentsEditOf({ agents_edit: "each_other" })).toBe("each_other");
    expect(agentsEditOf({ agents_edit: "own" })).toBe("own");
    expect(agentsEditOf({})).toBeUndefined();
    expect(agentsEditOf({ agents_edit: "later" })).toBeUndefined();
  });
  it("says what changed", () => {
    expect(agentsEditChangedMessage("each_other")).toBe("Agents edit each other's work too");
    expect(agentsEditChangedMessage("own")).toBe("Agents edit only their own work");
  });
});
