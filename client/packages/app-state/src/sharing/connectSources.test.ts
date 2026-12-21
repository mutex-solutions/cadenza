import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { connectSources } from "./connectSources.ts";

const client = (call: (name: string, opts?: unknown) => Promise<unknown>) =>
  ({ call: vi.fn(call) }) as unknown as Client & { call: ReturnType<typeof vi.fn> };

describe("connectSources", () => {
  it("asks on the first source, confirms the same code on the second, then collects the connection", async () => {
    const from = client(async (name) =>
      name === "connection-start" ? { id: "cs_1", code: "ABCD-1234", status: "pending" } : { id: "cs_1", status: "connected" },
    );
    const to = client(async () => ({ name: "home.example" }));
    await connectSources(from, to, "https://share.example");
    expect(from.call.mock.calls).toEqual([
      ["connection-start", { body: { url: "https://share.example" } }],
      ["connection-status", { params: { id: "cs_1" } }],
    ]);
    expect(to.call.mock.calls).toEqual([["connection-approve", { body: { code: "ABCD-1234" } }]]);
  });

  it("fails when the first source doesn't end up connected", async () => {
    const from = client(async (name) =>
      name === "connection-start" ? { id: "cs_1", code: "ABCD-1234", status: "pending" } : { id: "cs_1", status: "pending" },
    );
    const to = client(async () => ({}));
    await expect(connectSources(from, to, "https://share.example")).rejects.toThrow("didn't finish connecting");
  });

  it("confirms nothing when the second source can't be asked", async () => {
    const from = client(async () => {
      throw new Error("That source is in Local mode");
    });
    const to = client(async () => ({}));
    await expect(connectSources(from, to, "https://share.example")).rejects.toThrow("Local mode");
    expect(to.call).not.toHaveBeenCalled();
  });
});
