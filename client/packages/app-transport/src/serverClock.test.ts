import { afterEach, beforeEach, expect, it, vi } from "vitest";

const MIN = 60_000;
const DAY = 24 * 60 * MIN;
const NOW = Date.UTC(2026, 11, 29, 12);

let clock: typeof import("./serverClock.ts");
beforeEach(async () => {
  vi.useFakeTimers({ now: NOW });
  vi.resetModules();
  clock = await import("./serverClock.ts");
});
afterEach(() => vi.useRealTimers());

const says = (at: number) => ({ headers: new Headers({ Date: new Date(at).toUTCString() }) });

it.each([-DAY, -15 * MIN, 15 * MIN, DAY])("tells the server's time on a device %d ms off", (off) => {
  vi.setSystemTime(NOW + off);
  clock.hearServer("https://a", says(NOW));
  expect(clock.serverNow("https://a")).toBe(NOW);
  vi.advanceTimersByTime(5 * MIN);
  expect([clock.serverNow("https://a"), clock.serverNow()]).toEqual([NOW + 5 * MIN, NOW + 5 * MIN]);
  expect(clock.leftOf({ expires: NOW + 15 * MIN }, "https://a")).toBe(10 * MIN);
});

it("keeps to the device's clock while that is right, and with no server to ask", () => {
  expect(clock.serverNow()).toBe(NOW);
  clock.hearServer("https://a", { headers: new Headers() });
  expect(clock.clockError()).toBe(0);
  clock.hearServer("https://a", says(NOW - 5000));
  expect(clock.serverNow()).toBe(NOW);
});

it("doesn't follow one wrong server when another agrees with the device", () => {
  clock.hearServer("https://wrong", says(NOW + DAY));
  expect(clock.serverNow()).toBe(NOW + DAY);
  clock.hearServer("https://right", says(NOW));
  expect(clock.serverNow()).toBe(NOW);
  expect(clock.serverNow("https://wrong")).toBe(NOW + DAY);
});

it("counts on when somebody sets the clock back, and through a sleep", () => {
  const start = clock.steadyNow();
  vi.setSystemTime(NOW - DAY);
  vi.advanceTimersByTime(MIN);
  expect(clock.steadyNow() - start).toBe(MIN);
  // Asleep: only the time of day goes on.
  vi.setSystemTime(NOW - DAY + 61 * MIN);
  expect(clock.steadyNow() - start).toBe(61 * MIN);
});

it("counts seconds that are left from the answer, whatever the clocks say", () => {
  expect(clock.leftOf({ expires: 1, expires_in: 600 }, "https://a")).toBe(600_000);
});
