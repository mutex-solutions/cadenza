import { describe, expect, it, vi } from "vitest";
import { loadChoice, saveChoice } from "./prefs";
import type { SecureStoreLike } from "./session";

function store(initial: Record<string, string> = {}, failWrite = false): SecureStoreLike {
  const data = new Map(Object.entries(initial));
  return {
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => {
      if (failWrite) throw new Error("locked");
      data.set(k, v);
    },
    deleteItemAsync: async (k) => void data.delete(k),
  };
}

describe("phone preferences", () => {
  it("reads a stored choice when it is still allowed", async () => {
    const s = store({ "cadenza.group": "none" });
    expect(await loadChoice(s, "cadenza.group", "machine", ["machine", "none"])).toBe("none");
  });

  it("falls back for a missing, unknown or unreadable choice", async () => {
    expect(await loadChoice(store(), "k", "machine", ["machine", "none"])).toBe("machine");
    expect(await loadChoice(store({ k: "old" }), "k", "machine", ["machine", "none"])).toBe("machine");
    const broken: SecureStoreLike = {
      getItemAsync: async () => {
        throw new Error("locked");
      },
      setItemAsync: async () => undefined,
      deleteItemAsync: async () => undefined,
    };
    expect(await loadChoice(broken, "k", "machine", ["machine", "none"])).toBe("machine");
  });

  it("saves a choice and forgives a failed write", async () => {
    const set = vi.fn(async () => undefined);
    const s: SecureStoreLike = { getItemAsync: async () => null, setItemAsync: set, deleteItemAsync: async () => undefined };
    saveChoice(s, "k", "author");
    expect(set).toHaveBeenCalledWith("k", "author");
    expect(() => saveChoice(store({}, true), "k", "author")).not.toThrow();
  });
});
