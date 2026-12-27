import { expect, it } from "vitest";
import { accessSign, spokenAccess } from "./access.ts";

it("is a person only while no agent is allowed", () => {
  for (const words of ["Only you", "Only you · 1 invited", "Hidden from agents", "Hidden from agents · 2 invited"])
    expect(accessSign(words)).toEqual({ icon: "me" });
  for (const words of [
    "Agents see the title",
    "All my agents",
    "All your agents can read this",
    "Agents on vm0 + 2 more",
    "Codex can edit",
  ])
    expect(accessSign(words).icon).toBe("agents");
});

it("is named where the words beside it don't speak of agents", () => {
  expect(accessSign("Agents on vm0").name).toBeUndefined();
  expect(accessSign("Access level").name).toBe("Agents allowed");
  expect(spokenAccess("Access level")).toBe("Access level, Agents allowed");
  expect(spokenAccess("Only you")).toBe("Only you");
  expect(spokenAccess("")).toBe("");
});
