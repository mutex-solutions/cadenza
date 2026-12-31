import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { arrivedTest, testServer, type TestDeps } from "./notifyTest";

describe("a test that reached this phone", () => {
  it("is known by the relay's kind, or by an own Expo or Firebase project's words", () => {
    expect(arrivedTest({ title: "Test", data: { kind: "test", server: "s1" } })).toEqual({ server: "s1" });
    expect(arrivedTest({ title: "Cadenza", body: "Test notification: this device will get Cadenza alerts.", data: { url: "/" } })).toEqual(
      {},
    );
    expect(arrivedTest({ title: "Cadenza", body: "Test notification", data: { kind: "question" } })).toBeNull();
    expect(arrivedTest({ title: "Claude Code asks a question", body: "On “laptop”." })).toBeNull();
  });
});

describe("one server's test", () => {
  let arrive: (server?: string) => void;
  const deps = (o: Partial<TestDeps> = {}): TestDeps => ({
    send: async () => undefined,
    relayServer: "s1",
    onArrived: (heard) => {
      arrive = heard;
      return () => undefined;
    },
    wasAway: () => false,
    shown: async () => [],
    onSent: () => undefined,
    ...o,
  });
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("arrived only once the phone has it, not when the server says it sent one", async () => {
    const said = vi.fn();
    void testServer(deps()).then(said);
    await vi.advanceTimersByTimeAsync(2000);
    expect(said).not.toHaveBeenCalled();
    arrive("another");
    await vi.advanceTimersByTimeAsync(0);
    expect(said).not.toHaveBeenCalled();
    arrive("s1");
    await vi.advanceTimersByTimeAsync(0);
    expect(said).toHaveBeenCalledWith({ is: "arrived", seconds: 2 });
  });

  it("says after ten seconds that none came, and at once that the server didn't send", async () => {
    const late = testServer(deps());
    await vi.advanceTimersByTimeAsync(10_000);
    expect(await late).toEqual({ is: "late" });
    expect(await testServer(deps({ send: () => Promise.reject(new Error("503")) }))).toEqual({ is: "cant" });
  });

  it("looks among the phone's notifications when the app was away, and claims nothing it can't know", async () => {
    const away = { wasAway: () => true };
    const start = Date.now();
    const found = testServer(deps({ ...away, shown: async () => [{ server: "s1", at: start + 3000 }] }));
    const unknown = testServer(deps({ ...away, shown: async () => [{ server: "s1", at: start - 60_000 }] }));
    await vi.advanceTimersByTimeAsync(10_000);
    expect(await found).toEqual({ is: "arrived", seconds: 3 });
    expect(await unknown).toBeNull();
  });
});
