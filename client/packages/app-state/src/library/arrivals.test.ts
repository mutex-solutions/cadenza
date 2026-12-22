import { describe, expect, it } from "vitest";
import { arrivals } from "./arrivals.ts";

describe("arrivals", () => {
  it("counts only unseen rows newer than anything seen, not an older page loading", () => {
    const rows = [
      { id: "t9", updated_at: 300 },
      { id: "t1", updated_at: 200 },
      { id: "t0", updated_at: 100 },
    ];
    expect(arrivals(new Set(["t1"]), 200, rows)).toEqual(["t9"]);
    expect(arrivals(new Set(["t9", "t1"]), 300, rows)).toEqual([]);
  });
});
