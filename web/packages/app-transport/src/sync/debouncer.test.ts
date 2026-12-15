import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Debouncer } from "./debouncer.ts";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("Debouncer", () => {
  it("runs a burst under one key once, after the last request", () => {
    const d = new Debouncer(100, () => true);
    const f = vi.fn();
    d.run("k", f);
    vi.advanceTimersByTime(60);
    d.run("k", f);
    vi.advanceTimersByTime(60);
    expect(f).not.toHaveBeenCalled();
    vi.advanceTimersByTime(40);
    expect(f).toHaveBeenCalledTimes(1);
  });

  it("keeps keys apart, skips work when told not to run, and cancels everything", () => {
    let running = true;
    const d = new Debouncer(10, () => running);
    const a = vi.fn();
    const b = vi.fn();
    d.run("a", a);
    d.run("b", b);
    vi.advanceTimersByTime(10);
    expect([a.mock.calls.length, b.mock.calls.length]).toEqual([1, 1]);
    running = false;
    d.run("a", a);
    vi.advanceTimersByTime(10);
    expect(a).toHaveBeenCalledTimes(1);
    running = true;
    d.run("b", b);
    d.cancelAll();
    vi.advanceTimersByTime(10);
    expect(b).toHaveBeenCalledTimes(1);
  });
});
