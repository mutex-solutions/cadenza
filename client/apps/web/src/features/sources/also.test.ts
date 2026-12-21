import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { applyAlso, rememberAlso, takeAlso, type AlsoDeps } from "./also.ts";

function shelf() {
  const m = new Map<string, string>();
  return {
    m,
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  };
}

function deps(home: (name: string) => Promise<unknown>): AlsoDeps & { said: string[]; approve: ReturnType<typeof vi.fn> } {
  const said: string[] = [];
  const approve = vi.fn(async () => ({}));
  return {
    home: { call: vi.fn(home) } as unknown as Client,
    source: { name: "Work", url: "https://work.example", client: { call: approve } as unknown as Client },
    say: (m) => said.push(m),
    syncThrough: vi.fn(),
    said,
    approve,
  };
}

describe("what adding a source also asked for", () => {
  it("is kept for that source only, used once, and holds nothing but the two choices", () => {
    const tab = shelf();
    rememberAlso("work.example", { sync: true, publish: false }, tab);
    expect([...tab.m.values()]).toEqual([JSON.stringify({ id: "work.example", sync: true, publish: false })]);
    expect(takeAlso("other.example", tab)).toEqual({ sync: false, publish: false });
    rememberAlso("work.example", { sync: true, publish: true }, tab);
    expect(takeAlso("work.example", tab)).toEqual({ sync: true, publish: true });
    expect(takeAlso("work.example", tab)).toEqual({ sync: false, publish: false });
  });

  it("keeps nothing when neither was asked, and reads rubbish as nothing", () => {
    const tab = shelf();
    rememberAlso("work.example", { sync: true, publish: false }, tab);
    rememberAlso("work.example", { sync: false, publish: false }, tab);
    expect(tab.m.size).toBe(0);
    tab.setItem("cadenza.source-also", "{");
    expect(takeAlso("work.example", tab)).toEqual({ sync: false, publish: false });
  });

  it("connects this server to the source for public links, with the source's own sign-in confirming the code", async () => {
    const d = deps(async (name) => (name === "connection-start" ? { id: "cs_1", code: "ABCD-1234" } : { status: "connected" }));
    expect(await applyAlso({ sync: false, publish: true }, d)).toBe("/");
    expect(d.home.call).toHaveBeenCalledWith("connection-start", { body: { url: "https://work.example" } });
    expect(d.approve).toHaveBeenCalledWith("connection-approve", { body: { code: "ABCD-1234" } });
    expect(d.said).toEqual(["Public links can now be published on Work"]);
    expect(d.syncThrough).not.toHaveBeenCalled();
  });

  it("turns sync on through the source and opens Settings sync, even when public links couldn't be set up", async () => {
    const d = deps(async () => {
      throw new Error("refused");
    });
    expect(await applyAlso({ sync: true, publish: true }, d)).toBe("/settings/sync");
    expect(d.said).toEqual(["Couldn't set up public links on Work. Connect it under Settings → Sharing."]);
    expect(d.syncThrough).toHaveBeenCalledWith("https://work.example");
  });

  it("does nothing when nothing was asked", async () => {
    const d = deps(async () => ({}));
    expect(await applyAlso({ sync: false, publish: false }, d)).toBe("/");
    expect(d.home.call).not.toHaveBeenCalled();
    expect(d.said).toEqual([]);
  });
});
