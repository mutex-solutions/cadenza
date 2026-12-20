import { describe, expect, it } from "@jest/globals";
import { badgeFor } from "./badge";

describe("badgeFor", () => {
  it("sums what needs you once a source has answered, and waits until then", () => {
    expect(badgeFor([{ counts: null }, {}])).toBeNull();
    expect(badgeFor([{ counts: { needs_you: 2 } }, { counts: { needs_you: 1 } }, {}])).toBe(3);
    expect(badgeFor([{ counts: { needs_you: 0 } }])).toBe(0);
  });
});
