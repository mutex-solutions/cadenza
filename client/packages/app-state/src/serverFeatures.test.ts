import type { Client } from "@cadenza/app-transport";
import { describe, expect, it, vi } from "vitest";
import {
  askServerHas,
  askVersion,
  heardFeatures,
  heardHas,
  lastHeard,
  readVersion,
  serverHas,
  whenHas,
  whenHeard,
} from "./serverFeatures.ts";
import { whenServerSays } from "./whenServerSays.ts";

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

  /** A server whose answers are given by hand, in any order. */
  function byHand() {
    const reads: { yes: (...features: string[]) => void; no: () => void }[] = [];
    const c = server(
      () => new Promise((done, fail) => reads.push({ yes: (...features) => done({ features }), no: () => fail(new Error("offline")) })),
    );
    const told: (readonly string[] | undefined)[] = [];
    whenHeard(c, (features) => told.push(features));
    return { c, reads, told };
  }

  it("is not taken back by a read sent earlier that answers or fails later", async () => {
    const { c, reads, told } = byHand();
    const all = [readVersion(c), readVersion(c), readVersion(c)];
    reads[1]!.yes("share");
    await all[1];
    reads[0]!.yes("give");
    expect((await all[0])!.features).toEqual(["give"]);
    expect([told, lastHeard(c), heardHas(c, "give")]).toEqual([[["share"]], ["share"], false]);
    reads[2]!.yes("notes");
    await all[2];
    const [late, newer] = [readVersion(c), readVersion(c)];
    reads[4]!.yes("give");
    await newer;
    reads[3]!.no();
    await expect(late).rejects.toThrow("offline");
    expect([told, lastHeard(c)]).toEqual([[["share"], ["notes"], ["give"]], ["give"]]);
  });

  it("stays unanswered when a read sent earlier answers after a newer one failed, but is known for what an old answer is enough for", async () => {
    const { c, reads, told } = byHand();
    const [older, newer] = [readVersion(c), readVersion(c)];
    reads[1]!.no();
    await expect(newer).rejects.toThrow("offline");
    reads[0]!.yes("share");
    await older;
    expect([told, lastHeard(c), heardHas(c, "share")]).toEqual([[undefined], null, true]);
  });

  it("is told while a newer read is still on its way", async () => {
    const { c, reads, told } = byHand();
    const older = readVersion(c);
    void readVersion(c);
    reads[0]!.yes("share");
    await older;
    expect(told).toEqual([["share"]]);
  });

  it("is not shared from a request sent before a newer read", async () => {
    const { c, reads } = byHand();
    const before = askVersion(c);
    const change = readVersion(c);
    const after = askVersion(c);
    expect(c.call).toHaveBeenCalledTimes(3);
    reads[0]!.yes("agent-keys");
    reads[1]!.yes();
    await Promise.all([before, change]);
    expect(askVersion(c)).toBe(after);
    reads[2]!.yes("share");
    expect((await after).features).toEqual(["share"]);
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

it("tells each time the server answers whether it has one feature, and nothing when it gave no answer", async () => {
  const answers: (() => Promise<unknown>)[] = [
    async () => ({ features: ["notes"] }),
    async () => Promise.reject(new Error("offline")),
    async () => ({}),
  ];
  const client = { call: () => answers.shift()!() } as unknown as Parameters<typeof readVersion>[0];
  const told: boolean[] = [];
  const stop = whenHas(client, "notes", (has) => void told.push(has));
  await readVersion(client);
  await readVersion(client).catch(() => undefined);
  await readVersion(client);
  expect(told).toEqual([true, false]);
  stop();
  heardFeatures(client, ["notes"]);
  expect(told).toEqual([true, false]);
});
