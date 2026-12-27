import { ApiError } from "@cadenza/app-transport";
import { describe, expect, it } from "vitest";
import {
  dayOf,
  keptName,
  knowsNames,
  letterProblem,
  madeFrom,
  NAME_RULE,
  nameFrom,
  nameRefusal,
  startName,
  typedName,
  usedBeforeLine,
  wasLine,
} from "./names.ts";
import { notFree, own } from "../test/nameServer.ts";

const now = Date.UTC(2026, 11, 26, 5);

describe("@names", () => {
  it("tells a server that gives names from one that doesn't, also when the name is live", () => {
    expect(knowsNames(own({ handle: "mai", suggested: undefined }))).toBe(true);
    expect(knowsNames(own({ people_field: undefined, suggested: undefined }))).toBe(false);
  });

  it("keeps a name only while none is live", () => {
    expect(keptName(own())).toBe("mai.tran");
    expect(keptName(own({ handle: "mai" }))).toBe("");
    expect(keptName({})).toBe("");
  });

  it.each([
    ["Mai Trần", "mai.tran"],
    ["Đinh Long", "dinh.long"],
    ["Trần Thị Mai".normalize("NFD"), "tran.thi.mai"],
    ["mai+work@x.vn", "mai"],
    [" --Mai!! Tran?? ", "mai.tran"],
    ["梅", ""],
    ["a", ""],
    ["a".repeat(40), "a".repeat(28)],
  ])("makes a name of %s", (text, name) => expect(nameFrom(text)).toBe(name));

  it("explains wrong letters and offers what it can make of them, unchecked", () => {
    expect(letterProblem("Mai Trần")).toEqual({ error: NAME_RULE, offer: "Try:", names: ["mai.tran"] });
    expect(letterProblem("!")).toEqual({ error: NAME_RULE, offer: "Try:", names: [] });
    expect(letterProblem(" @Mai.Tran ")).toBeUndefined();
    expect(typedName(" @Mai.Tran ")).toBe("mai.tran");
  });

  it("says one thing for every name that can't be had, with the free ones", () => {
    expect(nameRefusal(notFree("mai.47", "mai.82"), "mai")).toEqual({
      error: "@mai isn't available.",
      offer: "Available:",
      names: ["mai.47", "mai.82"],
    });
    expect(nameRefusal(new ApiError("rate_limited", "x", 429, "y", undefined, { retryAfter: 2400 }), "mai")?.error).toBe(
      "Too many tries. Try again in 40 minutes.",
    );
    expect(nameRefusal(new ApiError("not_found", "nobody is @thu", 404), "mai")).toBeUndefined();
    expect(nameRefusal(new Error("x"), "mai")).toBeUndefined();
  });

  it("says what the name was made from, and leaves the field empty for a made-up one without an email", () => {
    expect(madeFrom(own())).toBe("Made from your email. You can change it now or later.");
    expect(madeFrom(own({ suggested_from: "company" }))).toMatch(/^Made from your company account\./);
    expect(madeFrom(own({ suggested_from: "name" }))).toMatch(/^Made from your name\./);
    expect(madeFrom(own({ suggested_from: "export" }))).toMatch(/^From the account you moved here\./);
    const madeUp = own({ suggested: "reader.4821", suggested_from: "nothing" });
    expect([startName(madeUp), madeFrom(madeUp)]).toEqual([
      "reader.4821",
      "Made up, so that you have one. You can change it now or later.",
    ]);
    const bare = own({ suggested: "reader.4821", suggested_from: "nothing", email: "" });
    expect(startName(bare)).toBe("");
    expect(madeFrom(bare)).toMatch(/^For example your first name\./);
    expect(madeFrom(bare, "thao")).toMatch(/^For example your first name\./);
  });

  it("doesn't say the server made a name that was typed", () => {
    expect(madeFrom(own(), "mai.tran")).toMatch(/^Made from your email\./);
    expect(madeFrom(own(), "mai")).toBe("You can change it later.");
  });

  it("says what somebody was called, and warns of somebody with a name you knew", () => {
    const march = Date.UTC(2027, 2, 26, 5);
    expect(wasLine({ was: "long.dinh", was_until: march }, now)).toBe("was @long.dinh until 26 March");
    expect(wasLine({}, now)).toBe("");
    expect(usedBeforeLine({ used_before: "Long Dinh", used_before_until: march }, now)).toBe(
      "Long Dinh used this name until March. This is somebody else.",
    );
    expect(usedBeforeLine({}, now)).toBe("");
    expect(dayOf(Date.UTC(2028, 0, 25, 5), now)).toBe("25 January 2028");
  });
});
