import { beforeEach, expect, it, jest } from "@jest/globals";
import { sendWaiting } from "../lib/notes/outbox";
import { Away, fakeLink, open, T } from "../lib/notes/session.fake";
import { NoteStore } from "../lib/notes/store";
import { noteDisk } from "./noteDisk";

// The phone's folders, in memory: path → text for files, a set of paths for folders.
const mockFs = {
  files: new Map<string, string>(),
  dirs: new Set<string>(),
  failRename: false,
  fullError: new Error(),
  capacity: 0,
  denied: false,
  failReserve: false,
};
const mockFree = () => mockFs.capacity - [...mockFs.files.values()].reduce((n, text) => n + text.length, 0);
jest.mock("expo-file-system", () => {
  const join = (parts: unknown[]) => parts.map((p) => (typeof p === "string" ? p : (p as { path: string }).path)).join("/");
  class File {
    path: string;
    constructor(...parts: unknown[]) {
      this.path = join(parts);
    }
    get name() {
      return this.path.split("/").pop() ?? "";
    }
    get exists() {
      return mockFs.files.has(this.path);
    }
    text = async () => mockFs.files.get(this.path) ?? "";
    create() {
      mockFs.files.set(this.path, "");
    }
    get size() {
      return mockFs.files.get(this.path)?.length ?? 0;
    }
    async write(text: string) {
      this.writeSync(text);
    }
    writeSync(text: string) {
      if (mockFs.failReserve && this.name === "reserve") throw new Error("cannot fill");
      if (mockFs.denied) throw new Error("permission denied");
      const room = mockFree() + this.size;
      mockFs.files.set(this.path, text.slice(0, room));
      if (room < text.length) throw mockFs.fullError;
    }
    delete() {
      if (mockFs.failReserve && this.name === "reserve") throw new Error("cannot remove");
      mockFs.files.delete(this.path);
    }
    rename(name: string) {
      if (mockFs.failRename) throw new Error("the app was closed");
      const text = mockFs.files.get(this.path) ?? "";
      mockFs.files.delete(this.path);
      mockFs.files.set(this.path.replace(/[^/]+$/, name), text);
    }
  }
  class Directory {
    path: string;
    constructor(...parts: unknown[]) {
      this.path = join(parts);
    }
    get exists() {
      return mockFs.dirs.has(this.path);
    }
    create() {
      mockFs.dirs.add(this.path);
    }
    list() {
      return [...mockFs.files.keys()].filter((p) => p.startsWith(this.path + "/")).map((p) => new File(p));
    }
    delete() {
      mockFs.dirs.delete(this.path);
      for (const p of [...mockFs.files.keys()]) if (p.startsWith(this.path + "/")) mockFs.files.delete(p);
    }
  }
  return {
    File,
    Directory,
    Paths: {
      document: "doc",
      get availableDiskSpace() {
        return mockFree();
      },
    },
  };
});

beforeEach(() => {
  mockFs.files.clear();
  mockFs.fullError = new Error("write failed: ENOSPC (No space left on device)");
  mockFs.dirs.clear();
  mockFs.failRename = false;
  mockFs.denied = false;
  mockFs.failReserve = false;
  mockFs.capacity = 8 * 1024 * 1024;
});

it("keeps each place's files in its own folder of the documents folder", async () => {
  await noteDisk("phone").write("a.json", "mine");
  await noteDisk("home.test").write("a.json", "home's");
  await noteDisk("home/test").write("a.json", "another's");
  expect(await noteDisk("phone").read("a.json")).toBe("mine");
  expect(await noteDisk("home.test").read("a.json")).toBe("home's");
  expect(await noteDisk("home/test").read("a.json")).toBe("another's");
  expect([...mockFs.files.keys()].every((p) => p.startsWith("doc/notes/"))).toBe(true);
  await noteDisk("home.test").clear();
  expect(await noteDisk("home.test").list()).toEqual([]);
  expect(await noteDisk("phone").list()).toEqual([{ name: "a.json" }]);
});

it("has the new text after a write that was stopped before its last step", async () => {
  const disk = noteDisk("phone");
  await disk.write("a.json", "old");
  mockFs.failRename = true;
  await expect(disk.write("a.json", "new")).rejects.toThrow();
  mockFs.failRename = false;
  // The app starts again: the list and the read both find the whole text.
  expect(await noteDisk("phone").list()).toEqual([{ name: "a.json" }]);
  expect(await noteDisk("phone").read("a.json")).toBe("new");
});

it("removes a file and reads nothing for one that is not there", async () => {
  const disk = noteDisk("phone");
  await disk.write("a.json", "x");
  await disk.remove("a.json");
  expect(await disk.read("a.json")).toBeUndefined();
});

const reserve = 256 * 1024;
const fill = () => (mockFs.capacity -= mockFree());

it("recovers offline words after the full phone closes the app and sends them on reconnect", async () => {
  const restart = () => new NoteStore(noteDisk("home"));
  const link = fakeLink();
  link.answer = () => Promise.reject(new Away("offline"));
  const n = open({ store: restart(), link });
  await n.store.list();
  await n.session.start();
  fill();
  const mine = T("Plan", "offline words");
  n.type(mine);
  expect(await n.session.safe()).toBe(false);
  expect(n.session.state.status).toBe("failed");
  fill(); // Other writes take the remaining space before Home.
  await n.session.keepNow();
  expect(link.saved).toEqual([]);

  const fresh = restart();
  expect(await fresh.get("n1")).toMatchObject({ text: mine, unsent: true });
  expect(await new NoteStore(noteDisk("other")).list()).toEqual([]);
  expect(mockFree()).toBe(0);
  mockFs.capacity += 8 * 1024 * 1024;
  const source = fakeLink();
  const outbox = { open: () => false, away: () => false, link: () => ({ ...source, shown: () => {} }) };
  expect(await sendWaiting(fresh, outbox)).toBe(1);
  expect(source.saved).toEqual([mine]);
  expect(await sendWaiting(restart(), outbox)).toBe(0);
  expect([...mockFs.files.values()].some((text) => text.length === reserve)).toBe(true);
});

it("shares one reserve, leaves it on unrelated errors and keeps newer saves and removals", async () => {
  const disk = noteDisk("phone");
  await disk.list();
  await noteDisk("home").list();
  expect(mockFs.capacity - mockFree()).toBe(reserve);
  fill();
  mockFs.denied = true;
  await expect(disk.write("a.json", "denied")).rejects.toThrow();
  expect(mockFree()).toBe(0);
  mockFs.denied = false;
  await expect(disk.write("a.json", "first")).rejects.toThrow();
  expect(await disk.read("a.json")).toBe("first");
  await disk.write("a.json", "newer");
  expect(await noteDisk("phone").read("a.json")).toBe("newer");
  await disk.remove("a.json");
  expect(await noteDisk("phone").list()).toEqual([]);
});

it("leaves the last whole file when even the released space is too small", async () => {
  const disk = noteDisk("home");
  await disk.write("a.json", "old");
  fill();
  await expect(disk.write("a.json", "x".repeat(reserve + 1))).rejects.toThrow();
  expect(mockFree()).toBe(reserve);
  expect(await noteDisk("home").read("a.json")).toBe("old");
  await disk.clear();
  expect(await noteDisk("home").list()).toEqual([]);
});

it("does not turn a successful save into a failure when the reserve cannot be filled or removed", async () => {
  mockFs.failReserve = true;
  const disk = noteDisk("home");
  await disk.write("a.json", "saved");
  expect(await disk.read("a.json")).toBe("saved");
});

it("discards the emergency copy even when its final rename failed", async () => {
  const disk = noteDisk("home");
  await disk.list();
  fill();
  mockFs.fullError = Object.assign(new Error("write failed"), { code: "ENOSPC" });
  mockFs.failRename = true;
  await expect(disk.write("a.json", "discard this")).rejects.toThrow();
  expect(mockFree()).toBe(reserve - "discard this".length);
  mockFs.failRename = false;
  await disk.remove("a.json");
  expect(await noteDisk("home").list()).toEqual([]);
});

it("leaves the last few hundred KiB for notes instead of refilling the reserve", async () => {
  mockFs.capacity = reserve + 4096;
  const disk = noteDisk("home");
  await disk.list();
  await disk.write("a.json", "saved");
  expect(mockFree()).toBe(mockFs.capacity - "saved".length);
});
