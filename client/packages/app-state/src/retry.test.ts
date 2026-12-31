import { describe, expect, it } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import { nextTryIn } from "./nextTry.ts";
import { retryDelay, SaveRetries } from "./retry.ts";

describe("retryDelay", () => {
  it("backs off from 2 s and settles at 30 s", () => {
    expect([0, 1, 2, 3, 4, 10].map((n) => retryDelay(n))).toEqual([2000, 4000, 8000, 16000, 30000, 30000]);
  });

  it("grows on to the longest pause it is given", () => {
    expect([3, 4, 7, 8, 5000].map((n) => retryDelay(n, undefined, 300_000))).toEqual([16_000, 32_000, 256_000, 300_000, 300_000]);
  });
});

it("waits at least as long as the server says before asking again", () => {
  const limited = (retryAfter?: number) => new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter });
  expect([limited(42), limited(3), limited(), new Error("no network"), undefined].map((e) => nextTryIn(e, 5000))).toEqual([
    42_000, 5000, 5000, 5000, 5000,
  ]);
  expect([retryDelay(0, limited(42)), retryDelay(4, limited(3))]).toEqual([42_000, 30_000]);
});

it("keeps a save back until the server takes one again, also when somebody types on", () => {
  const limited = new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter: 42 });
  const retries = new SaveRetries();
  expect(retries.pause(800, 1000)).toBe(800);
  expect([retries.failed(limited, 1000), retries.pause(800, 1000), retries.pause(800, 31_000), retries.pause(800, 43_000)]).toEqual([
    42_000, 42_000, 12_000, 800,
  ]);
  expect([retries.failed(new Error("no network"), 50_000), retries.pause(800, 50_000)]).toEqual([4000, 800]);
  expect(retries.failed(limited, 60_000, 5000)).toBe(42_000);
  retries.over();
  expect([retries.pause(800, 60_000), retries.failed(undefined, 60_000)]).toEqual([800, 2000]);
});
