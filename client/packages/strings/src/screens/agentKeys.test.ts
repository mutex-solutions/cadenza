import { describe, expect, it } from "vitest";
import * as shared from "../index.ts";
import { agentKeys } from "./agentKeys.ts";

describe("the words about keys for agents", () => {
  const said = JSON.stringify(agentKeys, (_key, value: unknown) =>
    typeof value === "function" ? (value as (...args: string[]) => string)("Studio", "registry.npmjs.org", "15:04") : value,
  );

  it("name the computer they are given and promise nothing", () => {
    expect(agentKeys.allowAgain("Studio")).toBe("Allow requests from Studio again");
    expect(agentKeys.use("Studio", "registry.npmjs.org", "15:04")).toContain("until 15:04 and see the replies");
    expect([agentKeys.used(1), agentKeys.used(3)]).toEqual(["Used once", "Used 3 times"]);
    expect(said).not.toMatch(/\b(is|are|stays?|keeps? it) (safe|secure|protected)\b|guarantee|never (see|leave)/i);
  });

  it("are not among the words every app loads", () => {
    expect(JSON.stringify(shared.S)).not.toContain(agentKeys.title);
    expect(Object.keys(shared)).not.toContain("agentKeys");
  });
});
