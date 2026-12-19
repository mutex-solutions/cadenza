import { describe, expect, it } from "vitest";
import { goneLine } from "./gone.ts";

describe("goneLine", () => {
  it("tells the person when a sender took back what they had (W-122)", () => {
    expect(goneLine("copy.taken_back")).toMatch(/took back/);
    expect(goneLine("copy.shared")).toBeNull();
  });
});
