import { describe, expect, it } from "vitest";
import type { SourcesState, SourceView } from "../sources/sourceModel.ts";
import { anyReading, combineCounts, needsEverywhere } from "./allCounts.ts";

const view = (id: string, total: number, matching: number, needs = 0, starred = 0): SourceView =>
  ({ source: { id, name: id, url: `https://${id}.test` }, status: "ok", needs, total, matching, starred }) as SourceView;

const state = (sources: SourceView[], only: string | null = null, enabled = true): SourcesState => ({
  enabled,
  sources,
  only,
  homeMode: "local",
  homeName: "Home",
  hostedOff: false,
  adding: false,
  addingUrl: "",
  session: "",
});

describe("combineCounts", () => {
  const home = { total: 10, matching: 3, needs_you: 0, starred: 1 };
  const two = [view("team", 5, 2, 8, 2), view("work", 7, 0)];

  it("adds every other source shown to this server's counts", () => {
    expect(combineCounts(home, state(two))).toEqual({ total: 22, matching: 5, needs_you: 8, starred: 3 });
  });

  it("leaves out the library of a server too old for the filter, but not what needs you there", () => {
    const old = { ...view("old", 9, 0, 2, 1), older: true };
    expect(combineCounts(home, state([old]))).toEqual({ total: 10, matching: 3, needs_you: 2, starred: 2 });
  });

  it("counts only the source picked", () => {
    expect(combineCounts(home, state(two, "team"))).toEqual({ total: 5, matching: 2, needs_you: 8, starred: 2 });
    expect(combineCounts(home, state(two, "home"))).toEqual(home);
  });

  it("is this server's counts with no other sources, and nothing before it answers", () => {
    expect(combineCounts(home, state([]))).toEqual(home);
    expect(combineCounts(home, state(two, null, false))).toEqual(home);
    expect(combineCounts(undefined, state(two))).toBeUndefined();
  });

  it("counts what needs you on every source for the tab title, whichever one is shown", () => {
    expect(needsEverywhere(1, state(two, "home"))).toBe(9);
    expect(needsEverywhere(1, state(two, null, false))).toBe(1);
  });
});

describe("anyReading", () => {
  it("is about the sources shown only", () => {
    const team = [view("work", 1, 1), { ...view("team", 1, 1), reading: true }];
    expect(anyReading(false, state(team))).toBe(true);
    expect(anyReading(false, state(team, "work"))).toBe(false);
    expect(anyReading(false, state(team, null, false))).toBe(false);
    expect(anyReading(true, state([], "work"))).toBe(false);
    expect(anyReading(true, state([], "home"))).toBe(true);
    expect(anyReading(true, state([], "work", false))).toBe(true);
  });
});
