// Check nearest ranks without starting a server or browser.
import { expect, test } from "@playwright/test";
import { percentiles } from "./timing.ts";

test("p95 and p99 use distinct observed samples, not the slowest of 100", () => {
  const samples = Array.from({ length: 100 }, (_, i) => 100 - i);
  expect(percentiles(samples)).toEqual({ p50: 50, p95: 95, p99: 99 });
});

test("fractional ranks round up", () => {
  expect(percentiles([4, 10, 2])).toEqual({ p50: 4, p95: 10, p99: 10 });
});
