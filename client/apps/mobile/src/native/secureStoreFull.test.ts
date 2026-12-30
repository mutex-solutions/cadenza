// Answers and comments on a phone whose storage is full: the real secure store wrapper and the real words, over a phone
// in memory that keeps secure values as Android does. There a value that didn't reach the disk is no error when it is
// set and reads back until the app closes; only a delete says that the disk is behind.
import { beforeEach, expect, it, vi } from "vitest";
import { signInKey, tokenKey, unsentKey } from "../lib/storeKeys";

const ROOM = 256 * 1024;
const phone = vi.hoisted(() => {
  const p = {
    capacity: 0,
    files: new Map<string, string>(),
    /** The secure values in memory and on the disk. */
    memory: new Map<string, string>(),
    disk: new Map<string, string>(),
    behind: false,
    broken: false,
    free: () => p.capacity - [...p.files.values(), ...p.disk.values()].reduce((n, text) => n + text.length, 0),
    commit(): boolean {
      if (!p.behind) return true;
      const size = (m: Map<string, string>) => [...m.values()].reduce((n, text) => n + text.length, 0);
      if (p.broken || p.free() < size(p.memory) - size(p.disk)) return false;
      p.disk = new Map(p.memory);
      p.behind = false;
      return true;
    },
  };
  return p;
});

vi.mock("expo-secure-store", () => ({
  WHEN_UNLOCKED_THIS_DEVICE_ONLY: 1,
  getItemAsync: async (k: string) => phone.memory.get(k) ?? null,
  setItemAsync: async (k: string, v: string) => {
    phone.memory.set(k, v);
    phone.behind = true;
    phone.commit();
  },
  deleteItemAsync: async (k: string) => {
    if (phone.memory.delete(k)) phone.behind = true;
    if (!phone.commit()) throw new Error("Could not delete the item from SecureStore");
  },
}));

vi.mock("expo-file-system", () => {
  const join = (parts: unknown[]) => parts.map((p) => (typeof p === "string" ? p : (p as { path: string }).path)).join("/");
  class File {
    path: string;
    constructor(...parts: unknown[]) {
      this.path = join(parts);
    }
    get exists() {
      return phone.files.has(this.path);
    }
    get size() {
      return phone.files.get(this.path)?.length ?? 0;
    }
    create() {
      phone.files.set(this.path, "");
    }
    writeSync(text: string) {
      if (phone.free() < text.length) throw new Error("ENOSPC");
      phone.files.set(this.path, text);
    }
    delete() {
      phone.files.delete(this.path);
    }
  }
  return {
    File,
    Paths: {
      document: "doc",
      get availableDiskSpace() {
        return phone.free();
      },
    },
  };
});

/** The app as it starts: secure values come from the disk, the words from them. */
async function start(...sources: string[]) {
  phone.memory = new Map(phone.disk);
  phone.behind = false;
  vi.resetModules();
  const { secureStore } = await import("./secureStore");
  const { unsent } = await import("../lib/unsent");
  for (const id of sources) await unsent.load(secureStore, id);
  return { unsent, secureStore };
}

const fill = () => (phone.capacity -= phone.free());
const hasReserve = () => [...phone.files.values()].some((text) => text.length === ROOM);

beforeEach(() => {
  phone.capacity = 8 * 1024 * 1024;
  phone.files.clear();
  phone.disk = new Map();
  phone.broken = false;
});

it("keeps an answer and a comment written on a full phone, each for its own server, also after a new start", async () => {
  const { unsent } = await start("home", "work");
  fill();
  unsent.keep("home", "q1", { choice: "Red", note: "Darker" });
  await unsent.saved("home");
  unsent.keep("work", "p1.comment", { text: "Shorter, please" });
  await unsent.saved("work");
  const after = (await start("home", "work")).unsent;
  expect(after.read("home", "q1")).toEqual({ choice: "Red", note: "Darker" });
  expect(after.read("work", "p1.comment")).toEqual({ text: "Shorter, please" });
  expect(after.read("work", "q1")).toEqual({});
});

it("says that words are not kept when there is no reserve, or it is gone", async () => {
  fill();
  const { unsent } = await start("home");
  unsent.keep("home", "q1", { note: "lost" });
  await expect(unsent.saved("home")).rejects.toThrow("Couldn't save on this phone. Free up some space and try again.");
  expect((await start("home")).unsent.read("home", "q1")).toEqual({});
});

it("says so when the phone is full again, keeps the words before, and makes the reserve again once there is room", async () => {
  const { unsent } = await start("home");
  fill();
  unsent.keep("home", "q1", { note: "kept" });
  await unsent.saved("home");
  expect(hasReserve()).toBe(false);
  fill();
  unsent.keep("home", "q1", { note: "kept, and more" });
  await expect(unsent.saved("home")).rejects.toThrow("Couldn't save on this phone");
  expect(phone.disk.get(unsentKey("home"))).toContain('"kept"');
  phone.capacity += 8 * ROOM;
  unsent.keep("home", "q1", { note: "kept, and more!" });
  await unsent.saved("home");
  expect(hasReserve()).toBe(true);
  expect((await start("home")).unsent.read("home", "q1")).toEqual({ note: "kept, and more!" });
});

it("leaves the reserve alone at a sign-out, for other values and when something else is wrong", async () => {
  const { unsent, secureStore } = await start("home");
  expect(hasReserve()).toBe(true);
  unsent.keep("home", "q1", { note: "Hm" });
  await unsent.saved("home");
  await unsent.forget("home");
  expect(phone.disk.size).toBe(0);
  phone.broken = true;
  unsent.keep("home", "q1", { note: "Hm" });
  await expect(unsent.saved("home")).rejects.toThrow();
  phone.broken = false;
  fill();
  await secureStore.setItemAsync(tokenKey("home"), "t").catch(() => undefined);
  await secureStore.setItemAsync(signInKey("home"), "s").catch(() => undefined);
  expect(hasReserve()).toBe(true);
});
