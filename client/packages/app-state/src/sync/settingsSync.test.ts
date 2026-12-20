import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { parseSyncChoice, stampChanges, syncCategory } from "./settingsSync.ts";

describe("settings sync", () => {
  it("stamps only the keys that changed", () => {
    expect(stampChanges({ theme: "dark", font: "geist" }, { theme: "light", font: "geist" }, { font: 3 }, 10)).toEqual({
      font: 3,
      theme: 10,
    });
  });

  it("applies only values newer than this client's", async () => {
    const call = vi.fn().mockResolvedValue({ settings: { theme: { v: "light", t: 20 }, font: { v: "mono", t: 5 } } });
    const out = await syncCategory(
      { call } as unknown as Client,
      "appearance",
      { theme: "dark", font: "geist" },
      { theme: 10, font: 9 },
      "web",
    );
    expect(out.apply).toEqual({ theme: "light" });
    expect(out.stamps).toEqual({ theme: 20, font: 9 });
  });

  it("sends local values with their stamps, never-stamped ones as 0, and applies the answer", async () => {
    const call = vi.fn().mockResolvedValue({ settings: { theme: { v: "light", t: 7, by: "laptop" }, size: { v: "m", t: 0 } } });
    const client = { call } as unknown as Client;
    const out = await syncCategory(client, "appearance", { theme: "dark", size: "m" }, { theme: 3 }, "phone");
    expect(call).toHaveBeenCalledWith("synced-settings-merge", {
      params: { category: "appearance" },
      body: { settings: { theme: { v: "dark", t: 3, by: "phone" }, size: { v: "m", t: 0, by: "phone" } } },
    });
    expect(out.apply).toEqual({ theme: "light" });
  });

  it("reads a stored choice, falling back to off", () => {
    expect(parseSyncChoice(null).on).toBe(false);
    expect(parseSyncChoice("{bad").on).toBe(false);
    expect(parseSyncChoice(JSON.stringify({ on: true, through: "https://h", categories: ["appearance", "tokens"] }))).toEqual({
      on: true,
      through: "https://h",
      categories: ["appearance"],
    });
  });
});
