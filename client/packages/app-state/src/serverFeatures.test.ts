import type { Client } from "@cadenza/app-transport";
import { describe, expect, it, vi } from "vitest";
import { askServerHas, serverHas } from "./serverFeatures.ts";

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
});
