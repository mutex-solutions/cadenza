import { expect, it } from "vitest";
import { readRecipient, validEmail, validHandle } from "./recipient.ts";

it("accepts bare and case-insensitive recipients but requires lowercase for your own handle", () => {
  const read = ["Mai", " @Mai.Tran ", " mai+work@example.com"].map(readRecipient);
  expect(read).toEqual([{ name: "@Mai" }, { name: "@Mai.Tran" }, { name: "mai+work@example.com" }]);
  expect(validHandle("Mai")).toBe(false);
  expect(validHandle("mai.tran")).toBe(true);
});

it("catches malformed addresses before sending", () => {
  for (const to of ["@!", "a@", "a@example", "a b@example.com", "a@@example.com"]) {
    expect(validEmail(to)).toBe(false);
    expect(readRecipient(to)).toEqual({ name: to, wrong: expect.stringContaining("@handle") });
  }
});
