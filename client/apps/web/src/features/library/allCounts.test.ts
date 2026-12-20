import { describe, expect, it } from "vitest";
import type { SourcesState, SourceView } from "../sources/sourceModel.ts";
import { combineCounts } from "./allCounts.ts";

const view = (id: string, total: number, matching: number): SourceView =>
  ({ source: { id, name: id, url: `https://${id}.test` }, status: "ok", needs: 0, total, matching, starred: 0 }) as SourceView;

const state = (sources: SourceView[], only: string | null = null, enabled = true): SourcesState => ({
  enabled,
  sources,
  only,
  homeMode: "local",
  homeName: "Home",
  hostedOff: false,
  adding: false,
  session: "",
});

describe("combineCounts", () => {
  const home = { total: 10, matching: 3 };
  const two = [view("team", 5, 2), view("work", 7, 0)];

  it("adds every other source shown to this server's counts", () => {
    expect(combineCounts(home, state(two))).toEqual({ total: 22, matching: 5 });
  });

  it("counts only the source picked", () => {
    expect(combineCounts(home, state(two, "team"))).toEqual({ total: 5, matching: 2 });
    expect(combineCounts(home, state(two, "home"))).toEqual({ total: 10, matching: 3 });
  });

  it("is this server's counts with no other sources, and nothing before it answers", () => {
    expect(combineCounts(home, state([]))).toEqual(home);
    expect(combineCounts(home, state(two, null, false))).toEqual(home);
    expect(combineCounts(undefined, state(two))).toBeUndefined();
  });
});
