import { describe, expect, it } from "vitest";
import { updateCheckFixed, updateCheckHint, updateCheckStaleIn, updateCheckText } from "./updateCheck.ts";

const now = new Date(2027, 0, 5, 9, 5).getTime();
const min = 60_000;
const text = (c: object) => updateCheckText({ state: "on", ...c }, now);

describe("updateCheckText", () => {
  it.each([
    [{ first_at: now + 60 * min }, "Starts on 5 Jan 2027, 10:05 at the earliest, after a day of running. Nothing has been sent yet."],
    [{ first_at: now }, "Starts within minutes. Nothing has been sent yet."],
    [{ first_at: now + 60 * min, last_at: 5, last_result: "ok" }, "Starts on 5 Jan 2027, 10:05 at the earliest, after a day of running."],
    [{}, "Starts after the server has run for a day. Nothing has been sent yet."],
    [{ state: "off" }, "Nothing has been sent."],
    [{ state: "off", last_at: now - 180 * min, last_result: "ok" }, "Last try: 3 h · answered"],
    [{ last_at: now - 5 * min, last_result: "http_401" }, "Last try: 5 min · no version (http_401)"],
    [{ last_at: now - 1000 }, "Last try: now · waiting for the answer"],
    [{ last_at: now - 5 * min }, "Last try: 5 min · no answer"],
    [
      { state: "ask" },
      "Once a day this server asks the Cadenza project for the newest version. It sends a random id, its own version, how it was " +
        "installed and its mode, and nothing about you. The project counts servers by it. Nothing is sent until you say yes.",
    ],
  ])("%o", (c, want) => expect(text(c)).toBe(want));

  it("says why there is no switch", () => {
    for (const [state, why] of [
      ["env_off", /DO_NOT_TRACK/],
      ["log", /nothing is sent/],
      ["no_key", /can't check for updates/],
    ] as const) {
      expect(updateCheckFixed({ state })).toBe(true);
      expect(text({ state })).toMatch(why);
    }
    for (const state of ["on", "off", "ask"]) expect(updateCheckFixed({ state })).toBe(false);
  });
});

describe("updateCheckHint", () => {
  it("tells a newer version always, and the rest once", () => {
    expect(updateCheckHint({ state: "on", new_version: "0.4.1" }, true)).toBe("Version 0.4.1 is out");
    expect(updateCheckHint({ state: "ask" }, false)).toBe("Check for updates?");
    expect(updateCheckHint({ state: "ask" }, true)).toBeUndefined();
    expect(updateCheckHint({ state: "on", first_at: 1 }, false)).toBe("Update check starts soon");
    expect(updateCheckHint({ state: "on", first_at: 1 }, true)).toBeUndefined();
    expect(updateCheckHint({ state: "on", last_at: 1 }, false)).toBeUndefined();
    expect(updateCheckHint(null, false)).toBeUndefined();
  });
});

describe("updateCheckStaleIn", () => {
  it.each([
    [{ first_at: now + 60 * min }, 60 * min],
    [{ first_at: now - 1 }, min],
    [{ first_at: now + 1e12 }, 24 * 60 * min],
    [{ last_at: now - 1000 }, 5000],
    [{ last_at: now - 5 * min }, undefined],
    [{ last_at: now - 1000, last_result: "ok" }, undefined],
    [{ state: "off", last_at: now }, undefined],
  ])("%o", (c, want) => expect(updateCheckStaleIn({ state: "on", ...c }, now)).toBe(want));
});
