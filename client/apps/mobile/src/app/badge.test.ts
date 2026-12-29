import { describe, expect, it, vi } from "vitest";
import { badgeFor, badgeShares, shareBadges, unheard } from "./badge";

const lib = (id: string, needs?: number) => ({ source: { id }, counts: needs === undefined ? null : { needs_you: needs } });

describe("badgeFor", () => {
  it("sums what needs you once a source has answered, and waits until then", () => {
    expect(badgeFor([{ counts: null }, {}])).toBeNull();
    expect(badgeFor([{ counts: { needs_you: 2 } }, { counts: { needs_you: 1 } }, {}])).toBe(3);
    expect(badgeFor([{ counts: { needs_you: 0 } }])).toBe(0);
  });
});

describe("unheard", () => {
  const heard = { ...lib("a", 0), reachable: true };
  it("names the signed-in sources that have not said in this run what needs you", () => {
    const libs = [heard, { ...heard, source: { id: "b" }, fromKept: true }, { ...heard, source: { id: "c" }, reachable: false }];
    expect(unheard(libs, ["a", "b", "c", "d"])).toEqual(["b", "c", "d"]);
  });
  it("names none when there is only one source", () => {
    expect(unheard([{ ...heard, fromKept: true }], ["a"])).toEqual([]);
  });
});

describe("badgeShares", () => {
  it("gives each source what needs you on the others, so its pushes badge the total", () => {
    expect([...badgeShares([lib("local", 5), lib("public", 4), lib("off")])]).toEqual([
      ["local", 4],
      ["public", 5],
    ]);
    expect(badgeShares([lib("off")]).size).toBe(0);
  });
});

describe("shareBadges", () => {
  it("tells each registered source once, again when its count or device changes, and retries a failure", async () => {
    const devices: Record<string, string | null> = { local: "d_1", public: null };
    const send = vi.fn(async () => undefined);
    const d = { deviceOf: async (id: string) => devices[id] ?? null, send, sent: new Map<string, string>() };
    await shareBadges(
      new Map([
        ["local", 4],
        ["public", 5],
      ]),
      d,
    );
    expect(send.mock.calls).toEqual([["local", "d_1", 4]]);
    await shareBadges(new Map([["local", 4]]), d);
    expect(send).toHaveBeenCalledTimes(1);
    await shareBadges(new Map([["local", 6]]), d);
    devices.local = "d_2";
    await shareBadges(new Map([["local", 6]]), d);
    expect(send.mock.calls.slice(1)).toEqual([
      ["local", "d_1", 6],
      ["local", "d_2", 6],
    ]);
    send.mockRejectedValueOnce(new Error("offline"));
    await shareBadges(new Map([["local", 7]]), d);
    await shareBadges(new Map([["local", 7]]), d);
    expect(send).toHaveBeenCalledTimes(5);
  });
});
