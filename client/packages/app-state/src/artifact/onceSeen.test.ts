import { expect, it, vi } from "vitest";
import { onceSeen } from "./onceSeen.ts";

function app(front: boolean) {
  const heard = new Set<() => void>();
  const state = { front };
  const change = (to: boolean) => {
    state.front = to;
    for (const f of [...heard]) f();
  };
  const onChange = (f: () => void) => {
    heard.add(f);
    return () => void heard.delete(f);
  };
  return { inFront: { now: () => state.front, onChange }, change, heard };
}

it("runs at once in front, and only once", () => {
  const a = app(true);
  const seen = vi.fn();
  onceSeen(a.inFront, seen);
  a.change(false);
  a.change(true);
  expect(seen).toHaveBeenCalledTimes(1);
});

it("waits in the background until the person is back, once", () => {
  const a = app(false);
  const seen = vi.fn();
  onceSeen(a.inFront, seen);
  a.change(false);
  expect(seen).not.toHaveBeenCalled();
  a.change(true);
  a.change(true);
  expect([seen.mock.calls.length, a.heard.size]).toEqual([1, 0]);
});

it("never runs once called off", () => {
  const a = app(false);
  const seen = vi.fn();
  onceSeen(a.inFront, seen)();
  a.change(true);
  expect(seen).not.toHaveBeenCalled();
});
