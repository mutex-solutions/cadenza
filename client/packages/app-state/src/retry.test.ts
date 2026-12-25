import { describe, expect, it } from "vitest";
import { retryDelay } from "./retry.ts";

describe("retryDelay", () => {
  it("backs off from 2 s and settles at 30 s", () => {
    expect([0, 1, 2, 3, 4, 10].map(retryDelay)).toEqual([2000, 4000, 8000, 16000, 30000, 30000]);
  });
});
