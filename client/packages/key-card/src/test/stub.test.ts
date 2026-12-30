import { expect, it } from "vitest";
import { keyChecks } from "../wire.ts";
import { gitHub, gitHubCode, KeyStub, passes, stubPlace } from "./stub.ts";

it("signs requests and computers that pass the real checks, until its server lies", () => {
  const stub = new KeyStub(() => 1_800_000_000);
  const computer = stub.computer();
  expect(keyChecks.checkPair(computer.statement, computer.sig, stubPlace).ok).toBe(true);
  const other = { ...stubPlace, server: "https://other.example" };
  expect(keyChecks.checkPair(computer.statement, computer.sig, other).ok).toBe(false);
  for (const how of ["same signature", "own signature"] as const)
    for (const row of [stub.ask(), stub.ask({ duration: 3600 }), stub.ask(gitHub), stub.ask(gitHubCode)]) {
      expect(passes(row)).toBe(true);
      stub.swapLock(row, how);
      expect(passes(row)).toBe(false);
    }
});
