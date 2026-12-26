/** A scriptable EventSource and fake-clock helpers for the sync engine's tests. */
import { afterEach, beforeEach, vi } from "vitest";
import type { Event as ChangeEvent } from "../../api.gen.ts";
import type { EventSourceLike } from "../types.ts";

export class FakeES implements EventSourceLike {
  static last: FakeES | null = null;
  static urls: string[] = [];
  listeners = new Map<string, ((e: MessageEvent<string>) => void)[]>();
  onerror: ((e: unknown) => void) | null = null;
  readyState = 0;
  closed = false;
  constructor(public url: string) {
    FakeES.last = this;
    FakeES.urls.push(url);
  }
  addEventListener(type: string, fn: (e: MessageEvent<string>) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn]);
  }
  emit(type: string, data: unknown = {}, id?: string) {
    for (const fn of this.listeners.get(type) ?? []) fn({ data: JSON.stringify(data), lastEventId: id ?? "" } as MessageEvent<string>);
  }
  close() {
    this.closed = true;
    this.readyState = 2;
  }
}

export const ev = (seq: number, kind: string, thread?: string): ChangeEvent => ({ seq, kind, thread, at: seq });

/** Runs timers forward, letting the engine's debounced work and polls happen. */
export async function flush(ms = 200) {
  await vi.advanceTimersByTimeAsync(ms);
}

/** Fake timers and a fresh FakeES record for every test in the file. */
export function installSyncTestClock() {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(Math, "random").mockReturnValue(0);
    FakeES.last = null;
    FakeES.urls = [];
  });
  afterEach(() => {
    vi.mocked(Math.random).mockRestore();
    vi.useRealTimers();
  });
}
