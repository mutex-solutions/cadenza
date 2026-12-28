import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { heardFeatures } from "../serverFeatures.ts";
import { askLibrary, OlderServer } from "./askLibrary.ts";

const fake = (features?: string[]) => {
  const call = vi.fn(async (name: string, _in?: unknown) => (name === "version" ? { features } : { items: [], as_of: 0 }));
  return { call, client: { call } as unknown as Client };
};

describe("asking for library rows", () => {
  it("asks for other people's artifacts where the server names sharing", async () => {
    const { call, client } = fake(["share"]);
    await askLibrary(client, { limit: 5 });
    expect(call).toHaveBeenLastCalledWith("library", { query: { limit: 5, originals: true } });
  });

  it("asks an older server as before, and for its version only once", async () => {
    const { call, client } = fake();
    await askLibrary(client, { limit: 5 });
    await askLibrary(client, { limit: 5 });
    expect(call).toHaveBeenLastCalledWith("library", { query: { limit: 5 } });
    expect(call.mock.calls.filter(([name]) => name === "version")).toHaveLength(1);
  });

  it("asks nothing more where a screen heard the version already", async () => {
    const { call, client } = fake();
    heardFeatures(client, ["share"]);
    await askLibrary(client, {});
    expect(call.mock.calls).toEqual([["library", { query: { originals: true } }]]);
  });
});

describe("a filter that only newer servers know", () => {
  const counts = { total: 1, matching: 1, needs_you: 0, starred: 0, clients: [], authors: [] };
  const server = (agents?: string[]) => {
    const now = { agents, asked: [] as unknown[] };
    const call = async (_name: string, o?: { query?: unknown }) => {
      now.asked.push(o?.query);
      return { items: [], as_of: 0, counts: { ...counts, ...(now.agents && { agents: now.agents }) } };
    };
    const client = { call } as unknown as Client;
    heardFeatures(client);
    return { now, client };
  };

  it.each([{ agent: "codex" }, { also: "approved,only_you" }])("is never sent to an older one: %o", async (query) => {
    const { now, client } = server();
    await expect(askLibrary(client, query)).rejects.toThrow(OlderServer);
    expect(now.asked).toEqual([{ limit: 1 }]);
  });

  it("is sent as soon as the server was updated, then without asking first", async () => {
    const { now, client } = server();
    await expect(askLibrary(client, { agent: "codex" })).rejects.toThrow(OlderServer);
    now.agents = [];
    await askLibrary(client, { agent: "codex" });
    await askLibrary(client, { agent: "codex" });
    expect(now.asked.slice(1)).toEqual([{ limit: 1 }, { agent: "codex" }, { agent: "codex" }]);
  });

  it("shows nothing of a server that became older meanwhile", async () => {
    const { now, client } = server(["codex"]);
    await askLibrary(client, {});
    now.agents = undefined;
    await expect(askLibrary(client, { agent: "codex" })).rejects.toThrow(OlderServer);
  });
});
