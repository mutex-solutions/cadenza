import { describe, expect, it } from "vitest";
import type { DiscoveredServer } from "./protocol";
import { ANNOUNCE_TTL_MS, ServerStore } from "./store";

function server(serverId: string, over: Partial<DiscoveredServer> = {}): DiscoveredServer {
  return {
    serverId,
    name: `Server ${serverId}`,
    mode: "local",
    url: `http://192.168.1.${serverId.length}:7380`,
    version: "0.2.4",
    ...over,
  };
}

describe("ServerStore", () => {
  it("dedupes by server id and keeps the latest announce in first-heard order", () => {
    const store = new ServerStore();
    store.record(server("home", { name: "Home" }), 0);
    store.record(server("work", { name: "Work", mode: "public" }), 0);
    store.record(server("home", { name: "Home renamed", url: "http://192.168.1.9:7380" }), 10);

    expect(store.list()).toEqual([
      server("home", { name: "Home renamed", url: "http://192.168.1.9:7380" }),
      server("work", { name: "Work", mode: "public" }),
    ]);
  });

  it("expires servers not seen for 15 seconds", () => {
    const store = new ServerStore();
    store.record(server("home"), 0);
    store.record(server("work"), 5_000);

    expect(store.prune(ANNOUNCE_TTL_MS - 1)).toBe(false);
    expect(store.list().map((s) => s.serverId)).toEqual(["home", "work"]);

    expect(store.prune(ANNOUNCE_TTL_MS)).toBe(true);
    expect(store.list().map((s) => s.serverId)).toEqual(["work"]);
  });

  it("refreshes a server's lifetime when it announces again", () => {
    const store = new ServerStore();
    store.record(server("home"), 0);
    store.record(server("work"), 0);
    store.record(server("home"), 10_000);

    expect(store.prune(ANNOUNCE_TTL_MS)).toBe(true);
    expect(store.list().map((s) => s.serverId)).toEqual(["home"]);

    expect(store.prune(ANNOUNCE_TTL_MS + 9_999)).toBe(false);
    expect(store.list().map((s) => s.serverId)).toEqual(["home"]);

    expect(store.prune(ANNOUNCE_TTL_MS + 10_000)).toBe(true);
    expect(store.list()).toEqual([]);
  });

  it("returns a fresh list and clears everything", () => {
    const store = new ServerStore();
    store.record(server("home"), 0);
    const snapshot = store.list();
    snapshot.pop();
    expect(store.list()).toHaveLength(1);

    store.clear();
    expect(store.list()).toEqual([]);
  });
});
