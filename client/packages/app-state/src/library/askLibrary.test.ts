import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { heardFeatures } from "../serverFeatures.ts";
import { askLibrary } from "./askLibrary.ts";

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
