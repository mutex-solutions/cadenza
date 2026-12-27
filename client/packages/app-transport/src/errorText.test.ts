import { PlainError } from "./apiError.ts";
import { afterEach, describe, expect, it, vi } from "vitest";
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
    const e = new ApiError("rate_limited", "too many attempts", 429, "try again in 42 s", undefined, { retryAfter: 42 });
    expect(errorLine(e)).toBe("Too many attempts. Try again in 42 s.");
  });
  const id = "abcdefghijklmnopqrstuvwxyz".replace("a", "7");
  it.each([
    [`question q_${id} is already withdrawn`, "Question is already withdrawn."],
    [`artifact t_${id} not found`, "Artifact not found."],
    [`artifact t_${id.slice(0, 16)} not found`, "Artifact not found."],
    [`t_${id} has no version to publish`, "This has no version to publish."],
    [
      `only your uploads and notes can be renamed; t_${id} is an agent's`,
      "Only your uploads and notes can be renamed; this is an agent's.",
    ],
    [`number 3 of t_${id} is a question, not a version`, "Number 3 of this is a question, not a version."],
    [`no signed-in device sd_${id}`, "No signed-in device."],
    [`question "q_${id}" is answered twice in this send, or has no id`, "Question is answered twice in this send, or has no id."],
    [`"t_${id}" doesn't sync`, "This doesn't sync."],
    [`"t_${id} plan" is too long`, `"t_${id} plan" is too long.`],
    ["my_notes.txt is too large", "my_notes.txt is too large."],
    [`the file my_${id}.txt is too large`, `The file my_${id}.txt is too large.`],
  ])("leaves out a raw id: %j reads %j", (message, want) => {
    expect(errorLine(new ApiError("conflict", message, 409))).toBe(want);
  });
  it("words any other error too", () => {
    expect(errorLine(new PlainError("down"))).toBe("Down.");
    expect(errorLine("offline")).toBe("Offline.");
  });
});

describe("an error that is not in our words", () => {
  const log = vi.spyOn(console, "warn").mockImplementation(() => undefined);
  afterEach(() => log.mockClear());
  const KEYCHAIN = "Calling the 'getValueWithKeyAsync' function has failed\n→ Caused by: A required entitlement is not present.";
  it.each([
    ["the phone's", Object.assign(new Error(KEYCHAIN), { code: "ERR_KEY_CHAIN" })],
    ["the network's", new TypeError("Failed to fetch")],
    ["the browser's", new DOMException("The quota has been exceeded.", "QuotaExceededError")],
    ["a mistake of ours", new TypeError("undefined is not an object (evaluating 'e.id')")],
    ["a bare object", { code: "E_FAIL", message: "NSCocoaErrorDomain 257" }],
  ])("%s says something went wrong, and its text goes to the log once", (_, raw) => {
    expect(errorLine(raw)).toBe("Something went wrong. Try again.");
    expect(errorParts(raw)).toEqual({ message: "Something went wrong. Try again." });
    expect(log.mock.calls).toEqual([[expect.any(String), raw]]);
  });
});
