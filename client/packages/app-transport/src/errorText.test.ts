import { describe, expect, it } from "vitest";
import { ApiError } from "./client.ts";
import { errorLine, errorParts, sentence } from "./errorText.ts";

describe("sentence", () => {
  it.each([
    ["that code isn't right: 4 tries left", "That code isn't right: 4 tries left."],
    ["check the code in the newest email", "Check the code in the newest email."],
    ["too many attempts", "Too many attempts."],
    ["Already a sentence.", "Already a sentence."],
    ["t_123 not found", "t_123 not found."],
    ["`cadenza login` again", "`cadenza login` again."],
    ["e-mail sent", "e-mail sent."],
    ["what now?", "What now?"],
    ["teammate@walk.test already has a copy of this", "teammate@walk.test already has a copy of this."],
    ["cadenza.example.com can't be reached", "cadenza.example.com can't be reached."],
    ["sent. try again", "Sent. try again."],
    ["  ", ""],
  ])("%j reads %j", (phrase, want) => {
    expect(sentence(phrase)).toBe(want);
  });
});

describe("errorLine", () => {
  it("joins the server's message and fix as sentences, the same in both apps", () => {
    const e = new ApiError("unauthorized", "that code isn't right: 4 tries left", 401, "check the code in the newest email");
    expect(errorLine(e)).toBe("That code isn't right: 4 tries left. Check the code in the newest email.");
    expect(errorParts(e)).toEqual({ message: "That code isn't right: 4 tries left.", fix: "Check the code in the newest email." });
  });
  it("shows a rate limit's wait", () => {
    const e = new ApiError("rate_limited", "too many attempts", 429, "try again in 42 s", undefined, 42);
    expect(errorLine(e)).toBe("Too many attempts. Try again in 42 s.");
  });
  it("words any other error too", () => {
    expect(errorLine(new Error("down"))).toBe("Down.");
    expect(errorLine("offline")).toBe("Offline.");
  });
});
