import type { Client } from "@cadenza/app-transport";
import { describe, expect, it, vi } from "vitest";
import { askServerHas, askVersion, serverHas, whenServerSays } from "./serverFeatures.ts";

const server = (version: () => Promise<unknown>) => ({ call: vi.fn(version) }) as unknown as Pick<Client, "call">;

describe("what a server can do", () => {
  it("is what it names, asked once", async () => {
    const c = server(async () => ({ features: ["undo-deny"] }));
    expect(await serverHas(c, "undo-deny")).toBe(true);
    expect(await serverHas(c, "undo-deny")).toBe(true);
    expect(c.call).toHaveBeenCalledTimes(1);
    expect(await serverHas(c, "delete-with-copies")).toBe(false);
  });

  it("is nothing on an older server or one that can't be reached, and asked again", async () => {
    const answers = [
      async () => ({ server: "0.3.1" }),
      () => Promise.reject(new Error("offline")),
      async () => ({ features: ["undo-deny"] }),
    ];
    const c = server(() => answers.shift()!());
    expect(await serverHas(c, "undo-deny")).toBe(false);
    expect(await serverHas(c, "undo-deny")).toBe(false);
    expect(await serverHas(c, "undo-deny")).toBe(true);
  });

  it("is not a no when the server can't be reached and the answer matters", async () => {
    const c = server(() => Promise.reject(new Error("offline")));
    await expect(askServerHas(c, "editing")).rejects.toThrow("offline");
  });

  it("is asked again in spite of an earlier yes when a wrong yes would do harm", async () => {
    const answers = [{ features: ["notes"] }, { features: [] }];
    const c = server(async () => answers.shift());
    expect(await askServerHas(c, "notes")).toBe(true);
    expect(await askServerHas(c, "notes", true)).toBe(false);
  });

  it("is one request for all who ask at the same time, also when it fails", async () => {
    const answers = [() => Promise.reject(new Error("offline")), async () => ({ features: ["share"] })];
    const c = server(() => answers.shift()!());
    const first = askVersion(c).catch((e: Error) => e.message);
    expect(await serverHas(c, "share")).toBe(false);
    expect(await first).toBe("offline");
    expect(c.call).toHaveBeenCalledTimes(1);
    const later = askVersion(c);
    expect(await serverHas(c, "share")).toBe(true);
    expect((await later).features).toEqual(["share"]);
    expect(c.call).toHaveBeenCalledTimes(2);
  });

  it("is told to a screen once the server says it, also after it could not be asked", async () => {
    vi.useFakeTimers();
    const answers = [() => Promise.reject(new Error("starting")), async () => ({ features: ["put-back"] })];
    const c = server(() => answers.shift()!());
    const tell = vi.fn();
    const stop = whenServerSays(c, "put-back", tell);
    await vi.advanceTimersByTimeAsync(0);
    expect(tell).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(2000);
    expect(tell.mock.calls).toEqual([[true]]);
    stop();
    vi.useRealTimers();
  });

  it("asks nothing more once the screen is gone", async () => {
    vi.useFakeTimers();
    const c = server(() => Promise.reject(new Error("offline")));
    const stop = whenServerSays(c, "put-back", vi.fn());
    await vi.advanceTimersByTimeAsync(0);
    stop();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(c.call).toHaveBeenCalledTimes(1);
    vi.useRealTimers();
  });
});
