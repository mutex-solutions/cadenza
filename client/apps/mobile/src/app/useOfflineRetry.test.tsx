import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { useOfflineRetry } from "./useOfflineRetry";

/** A library with one source whose reachability the test flips. */
function fakeLibrary() {
  const listeners = new Set<() => void>();
  const lib = { source: { id: "lan" }, signedIn: true, reachable: false };
  let serverUp = false;
  const library = {
    getState: () => ({ libs: [lib] }) as never,
    subscribe: (f: () => void) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    reload: jest.fn(async (_id?: string) => {
      lib.reachable = serverUp;
      listeners.forEach((f) => f());
    }),
  };
  return { library, up: () => (serverUp = true) };
}

beforeEach(() => {
  jest.useFakeTimers();
});
afterEach(() => {
  jest.useRealTimers();
});

describe("useOfflineRetry (QA F12)", () => {
  it("tries an offline source again with backoff, and stops once it answers", async () => {
    const { library, up } = fakeLibrary();
    await renderHook(() => useOfflineRetry(library as never));
    await act(async () => void jest.advanceTimersByTime(1999));
    expect(library.reload).not.toHaveBeenCalled();
    await act(async () => void jest.advanceTimersByTime(1));
    expect(library.reload).toHaveBeenCalledTimes(1);
    expect(library.reload).toHaveBeenLastCalledWith("lan");
    await act(async () => void jest.advanceTimersByTime(3999));
    expect(library.reload).toHaveBeenCalledTimes(1);
    up();
    await act(async () => void jest.advanceTimersByTime(1));
    expect(library.reload).toHaveBeenCalledTimes(2);
    await act(async () => void jest.advanceTimersByTime(120_000));
    expect(library.reload).toHaveBeenCalledTimes(2);
  });

  it("stops trying when the screen goes away", async () => {
    const { library } = fakeLibrary();
    const h = await renderHook(() => useOfflineRetry(library as never));
    await h.unmount();
    await act(async () => void jest.advanceTimersByTime(60_000));
    expect(library.reload).not.toHaveBeenCalled();
  });
});
