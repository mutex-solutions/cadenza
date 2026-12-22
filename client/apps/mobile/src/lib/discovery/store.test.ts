import { describe, expect, it } from "vitest";
import type { DiscoveredServer } from "./protocol";
import { ANNOUNCE_TTL_MS, MAX_SERVERS, ServerStore } from "./store";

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
  it("keeps the latest announce per server id and address, in first-heard order", () => {
    const store = new ServerStore();
    expect(store.record(server("home", { name: "Home" }), 0)).toBe(true);
    expect(store.record(server("work", { name: "Work", mode: "public" }), 0)).toBe(true);
    expect(store.record(server("home", { name: "Home renamed" }), 10)).toBe(true);
    expect(store.record(server("home", { name: "Home renamed" }), 20)).toBe(false);

    expect(store.list()).toEqual([server("home", { name: "Home renamed" }), server("work", { name: "Work", mode: "public" })]);
  });

  it("lists a replayed server id at another address as its own row, not a move", () => {
    const store = new ServerStore();
    store.record(server("home"), 0);
    expect(store.record(server("home", { url: "http://192.168.1.66:7380" }), 10)).toBe(true);

    expect(store.list().map((s) => s.url)).toEqual([server("home").url, "http://192.168.1.66:7380"]);
  });

  it("holds at most MAX_SERVERS rows until some expire", () => {
    const store = new ServerStore();
    for (let i = 0; i < MAX_SERVERS + 5; i++) store.record(server(`s${i}`, { url: `http://192.168.1.${i + 1}:7380` }), 0);
    expect(store.list()).toHaveLength(MAX_SERVERS);
    expect(store.record(server("late", { url: "http://192.168.2.1:7380" }), 1)).toBe(false);

    store.prune(ANNOUNCE_TTL_MS);
    expect(store.record(server("late", { url: "http://192.168.2.1:7380" }), ANNOUNCE_TTL_MS)).toBe(true);
    expect(store.list().map((s) => s.serverId)).toEqual(["late"]);
  });

  it("expires servers not seen for 30 seconds", () => {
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
