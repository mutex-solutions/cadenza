import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";
import { arrivals, canRemoveReceived, GATHER_MS, removeReceived, type Arrival } from "./received.ts";

const mai = { id: "o_mai", handle: "mai", name: "Mai Tran", server: "c.test" };
const bao = { id: "o_bao", handle: "bao", name: "", server: "c.test" };
const copy = (id: string, over: Partial<SharedItem> = {}) =>
  ({
    id,
    from: mai,
    state: "accepted",
    kind: "post",
    title: `Plan ${id}`,
    link: `https://x.test/s/${id}`,
    ...over,
  }) as SharedItem;
const fake = (call: (name: string) => unknown) => {
  const fn = vi.fn(async (name: string) => call(name));
  return { fn, client: { call: fn } as unknown as Client };
};

describe("what arrives from someone you always accept", () => {
  beforeEach(() => void vi.useFakeTimers({ now: 1_000_000_000 }));
  afterEach(() => void vi.useRealTimers());

  async function hear(items: SharedItem[], events: { ref?: string; kind?: string; ago?: number }[], call?: () => unknown, source = "") {
    const { fn, client } = fake(call ?? (() => ({ items })));
    const said: Arrival[] = [];
    const on = arrivals(
      client,
      (a) => said.push(a),
      () => source,
    );
    for (const [seq, e] of events.entries()) on({ seq, kind: e.kind ?? "copy.shared", ref: e.ref, at: Date.now() - (e.ago ?? 0) });
    await vi.advanceTimersByTimeAsync(GATHER_MS);
    return { fn, said, on };
  }

  it("says who shared what, with its link, and never opens the copy to find out", async () => {
    const { fn, said } = await hear([copy("c2"), copy("c1")], [{ ref: "c1" }]);
    expect(said).toEqual([{ text: "Mai Tran shared “Plan c1” with you", link: "https://x.test/s/c1", title: "Plan c1" }]);
    expect(fn.mock.calls.map((c) => c[0])).toEqual(["shared"]);
  });

  it("makes one message of several, and reads the list once", async () => {
    const { fn, said } = await hear([copy("c1"), copy("c2")], [{ ref: "c1" }, { ref: "c2" }]);
    expect(said).toEqual([{ text: "Mai Tran shared 2 things with you" }]);
    expect(fn).toHaveBeenCalledTimes(1);
    const two = await hear([copy("c1"), copy("c2", { from: bao })], [{ ref: "c1" }, { ref: "c2" }]);
    expect(two.said).toEqual([{ text: "2 things were shared with you" }]);
  });

  it("says on which source, when there are several", async () => {
    const one = await hear([copy("c1")], [{ ref: "c1" }], undefined, "Mutex");
    expect(one.said[0]?.text).toBe("Mai Tran shared “Plan c1” with you on Mutex");
    const two = await hear([copy("c1"), copy("c2")], [{ ref: "c1" }, { ref: "c2" }], undefined, "Mutex");
    expect(two.said[0]?.text).toBe("Mai Tran shared 2 things with you on Mutex");
  });

  it("says nothing twice, nor of what is old, gone, only a request or another change", async () => {
    const { fn, said, on } = await hear([copy("c1")], [{ ref: "c1" }]);
    on({ seq: 9, kind: "copy.shared", ref: "c1", at: Date.now() });
    await vi.advanceTimersByTimeAsync(GATHER_MS);
    expect(said).toHaveLength(1);
    expect(fn).toHaveBeenCalledTimes(1);
    const none = await hear(
      [copy("c1", { state: "request" }), copy("c2")],
      [{ ref: "c1" }, { ref: "c2", ago: 2 * 60 * 60 * 1000 }, { ref: "c3" }, { ref: "c2", kind: "share.decided" }],
    );
    expect(none.said).toEqual([]);
  });

  it("stays quiet when the list can't be read", async () => {
    const { said } = await hear([], [{ ref: "c1" }], () => {
      throw new Error("offline");
    });
    expect(said).toEqual([]);
  });
});

describe("removing a copy from your library", () => {
  it("removes it, names it, and Undo brings it back", async () => {
    const { fn, client } = fake(() => undefined);
    const out = await removeReceived(client, "c1", "Plan");
    expect(fn).toHaveBeenLastCalledWith("shared-remove", { params: { id: "c1" } });
    expect(out.message).toBe("Removed “Plan” from your library");
    expect(await out.undo?.()).toBe("“Plan” is back");
    expect(fn).toHaveBeenLastCalledWith("shared-undo", { params: { id: "c1" } });
  });

  it("is offered only by a server that names it", async () => {
    expect(await canRemoveReceived(fake(() => ({ features: ["remove-received"] })).client)).toBe(true);
    expect(await canRemoveReceived(fake(() => ({})).client)).toBe(false);
  });
});
