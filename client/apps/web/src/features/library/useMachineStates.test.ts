import { describe, expect, it } from "vitest";
import { machineState } from "./useMachineStates.ts";

describe("machineState", () => {
  it("says online for a machine seen in the last minutes, else when it was seen", () => {
    const now = 10 * 3_600_000;
    expect(machineState(now - 60_000, now)).toEqual({ online: true, text: "online" });
    expect(machineState(now - 3 * 3_600_000, now).text).toMatch(/^offline · seen .+ ago$/);
    expect(machineState(undefined, now)).toEqual({ online: false, text: "offline" });
  });
});
