import { expect, it } from "vitest";
import { recipientError, validEmail, validHandle } from "./recipient.ts";

it("accepts bare and case-insensitive recipients but requires lowercase for your own handle", () => {
  for (const to of ["Mai", " @Mai.Tran ", "mai+work@example.com"]) expect(recipientError(to)).toBe("");
  expect(validHandle("Mai")).toBe(false);
  expect(validHandle("mai.tran")).toBe(true);
});

it("catches malformed addresses before sending", () => {
  for (const to of ["@!", "a@", "a@example", "a b@example.com", "a@@example.com"]) {
    expect(validEmail(to)).toBe(false);
    expect(recipientError(to)).toContain("@handle");
  }
});
