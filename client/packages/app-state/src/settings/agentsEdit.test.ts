import { describe, expect, it } from "vitest";
import { AGENTS_EDIT, agentsEditChangedMessage, agentsEditOf } from "./agentsEdit.ts";

describe("Agents may edit", () => {
  it("offers only their own work first, then each other's work too", () => {
    expect(AGENTS_EDIT.map((c) => [c.value, c.title])).toEqual([
      ["own", "Only their own work"],
      ["each_other", "Each other's work too"],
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
