import { describe, expect, it } from "vitest";
import { codeDigits, codeSentTo, resendLabel } from "./emailCode.ts";

describe("emailed codes", () => {
  it.each([
    ["123456", "123456"],
    ["123 456", "123456"],
    ["123-456", "123456"],
    [" 12345678 ", "123456"],
    ["abc", ""],
    ["12a3", "123"],
  ])("keeps the digits of %j", (typed, want) => {
    expect(codeDigits(typed)).toBe(want);
  });
  it("says where the code went and when it can be sent again", () => {
    expect(codeSentTo(" me@acme.dev ")).toBe("Enter the code we sent to me@acme.dev.");
    expect(resendLabel(12)).toBe("Resend in 12s");
    expect(resendLabel(0)).toBe("Resend");
  });
});
