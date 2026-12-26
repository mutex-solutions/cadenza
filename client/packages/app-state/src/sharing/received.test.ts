import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";
import { arrivals, GATHER_MS, letYourselfIn, removeReceived, type Arrival } from "./received.ts";
import { receivedItems } from "./waiting.ts";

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
const fake = (call: (name: string) => unknown, features?: string[]) => {
  const fn = vi.fn(async (name: string, _in?: unknown) => (features && name === "version" ? { features } : call(name)));
  return { fn, client: { call: fn } as unknown as Client };
};

const listed = (fn: { mock: { calls: unknown[][] } }) => fn.mock.calls.filter(([name]) => name === "shared").length;

describe("the list of what people sent you", () => {
  it.each([
    ["has pages where the server can tell people about them", ["give"], { from: "o_mai", pages: true }],
    ["asks an older server as before", [], { from: "o_mai" }],
    [
      "has artifacts themselves where the server names sharing",
      ["give", "share"],
      { from: "o_mai", pages: true, what: "copy,page,original" },
    ],
  ])("%s", async (_, features, query) => {
    const { fn, client } = fake(() => ({ items: [copy("c1")] }), features);
    expect(await receivedItems(client, "o_mai")).toEqual([copy("c1")]);
    expect(fn).toHaveBeenLastCalledWith("shared", { query });
  });

  it("does not read as empty while the server can't say whether it has pages", async () => {
    const page = copy("p1", { what: "page" });
    let up = false;
    const call = vi.fn(async (name: string, input?: { query?: { pages?: boolean } }) => {
      if (name !== "version") return { items: input?.query?.pages ? [page] : [] };
      if (!up) throw new Error("starting");
      return { features: ["give"] };
    });
    const client = { call } as unknown as Client;
    await expect(receivedItems(client)).rejects.toThrow("starting");
    up = true;
    expect(await receivedItems(client)).toEqual([page]);
  });

  it("gives the message of a public page somebody told you about", async () => {
    vi.useFakeTimers({ now: 1_000_000_000 });
    // As the server does: a page is in the list only when it is asked for.
    const page = copy("p1", { what: "page", title: "Prices", link: "https://x.test/p/p1" });
    const call = vi.fn(async (name: string, input?: { query?: { pages?: boolean } }) =>
      name === "version" ? { features: ["give"] } : { items: input?.query?.pages ? [page] : [] },
    );
    const said: Arrival[] = [];
    arrivals(
      { call } as unknown as Client,
      (a) => said.push(a),
      () => "",
    )({ seq: 1, kind: "copy.shared", ref: "p1", at: Date.now() });
    await vi.advanceTimersByTimeAsync(GATHER_MS);
    vi.useRealTimers();
    expect(said).toEqual([{ text: "Mai Tran shared “Prices” with you", link: "https://x.test/p/p1", title: "Prices" }]);
  });
});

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
    expect(fn.mock.calls.map((c) => c[0])).toEqual(["version", "shared"]);
  });

  it("makes one message of several, and reads the list once", async () => {
    const { fn, said } = await hear([copy("c1"), copy("c2")], [{ ref: "c1" }, { ref: "c2" }]);
    expect(said).toEqual([{ text: "Mai Tran shared 2 things with you" }]);
    expect(listed(fn)).toBe(1);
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
    expect(listed(fn)).toBe(1);
    const none = await hear(
      [copy("c1", { state: "request" }), copy("c2")],
      [{ ref: "c1" }, { ref: "c2", ago: 2 * 60 * 60 * 1000 }, { ref: "c3" }, { ref: "c2", kind: "share.decided" }],
    );
    expect(none.said).toEqual([]);
  });

  describe("an artifact itself", () => {
    const now = 1_000_000_000;
    const plan = copy("t1", { what: "original", role: "edit", link: undefined, created_at: now });
    const changed = { ref: "t1", kind: "shared.changed" };

    it("is said with its id, which opens it", async () => {
      const { said } = await hear([plan], [changed]);
      expect(said).toEqual([{ text: "Mai Tran shared “Plan t1” with you", artifact: "t1", title: "Plan t1" }]);
    });

    it("is no news when you accepted it yourself, when only your role changed, or when it closed", async () => {
      expect((await hear([plan], [changed, { ref: "t1", kind: "share.decided" }])).said).toEqual([]);
      expect((await hear([{ ...plan, created_at: now - 5 }], [changed])).said).toEqual([]);
      expect((await hear([], [changed])).said).toEqual([]);
    });

    it("is no news when you let yourself in by a link, also when the event comes first", async () => {
      const { client } = fake(() => ({ items: [plan] }));
      const said: Arrival[] = [];
      arrivals(
        client,
        (a) => said.push(a),
        () => "",
      )({ seq: 1, kind: "shared.changed", ref: "t1", at: now });
      letYourselfIn(client, plan);
      await vi.advanceTimersByTimeAsync(GATHER_MS);
      expect(said).toEqual([]);
      // Let in again later by somebody: that is another arrival.
      expect((await hear([{ ...plan, created_at: now + GATHER_MS }], [changed])).said).toHaveLength(1);
    });

    it("doesn't make news of a copy you have, whose list changed", async () => {
      expect((await hear([copy("t1", { created_at: now })], [changed])).said).toEqual([]);
    });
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
});
