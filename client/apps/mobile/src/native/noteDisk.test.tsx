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
  space: (): number | null => mockFree(),
  failAt: "",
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
      if (mockFs.failAt === "rename" && !mockFree()) throw new Error("rename failed");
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
      if (mockFs.failAt === "mkdir" && !mockFree()) throw new Error("creation failed");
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
        return mockFs.space();
      },
    },
  };
});

beforeEach(() => {
  mockFs.files.clear();
  mockFs.fullError = new Error("write failed: ENOSPC (No space left on device)");
  mockFs.dirs.clear();
  mockFs.space = mockFree;
  mockFs.failAt = "";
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
  expect(await n.session.safe()).toBe(true);
  fill(); // Other writes take the remaining space before Home.
  await n.session.keepNow();
  // The words are on the phone, so nothing says that they are not.
  expect(n.session.state).toMatchObject({ status: "onPhone", error: undefined });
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
  const free = mockFree();
  mockFs.denied = true;
  await expect(disk.write("a.json", "denied")).rejects.toThrow();
  expect(mockFree()).toBe(free);
  mockFs.denied = false;
  fill();
  await disk.write("a.json", "first");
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

it("prepares each source folder with the shared reserve and removes only that folder on leaving", async () => {
  await noteDisk("phone").list();
  const disk = noteDisk("home");
  await disk.list();
  expect(mockFs.dirs.size).toBe(2);
  await disk.clear();
  expect(mockFs.dirs.size).toBe(1);
  expect(mockFree()).toBe(mockFs.capacity - reserve);
});

it.each(["mkdir", "write", "rename"])("keeps the words on a generic %s failure without room", async (step) => {
  await noteDisk("phone").list();
  const disk = noteDisk("home");
  if (step !== "mkdir") await disk.list();
  fill();
  const text = "first words";
  if (step === "rename") mockFs.capacity += text.length;
  mockFs.failAt = step;
  mockFs.fullError = new Error("write failed");
  await disk.write("a.json", text);
  expect(mockFs.files.has("doc/notes/reserve")).toBe(false);
  expect(await noteDisk("home").read("a.json")).toBe(text);
  mockFs.capacity += 8 * reserve;
  await disk.list();
  expect(mockFs.files.get("doc/notes/reserve")).toHaveLength(reserve);
});

it("finishes a rename without needing room for a second copy of a large note", async () => {
  const disk = noteDisk("home");
  await disk.list();
  fill();
  const text = "x".repeat(reserve + 1);
  mockFs.capacity += text.length;
  mockFs.failAt = "rename";
  await disk.write("a.json", text);
  expect(await noteDisk("home").read("a.json")).toBe(text);
});

it("checks free space before removing a partial write", async () => {
  const disk = noteDisk("home");
  await disk.list();
  fill();
  mockFs.capacity += reserve;
  mockFs.fullError = new Error("write failed");
  const text = "x".repeat(reserve + 1);
  await disk.write("a.json", text);
  expect((await disk.read("a.json"))?.length).toBe(text.length);
});

it.each([reserve - 1, reserve, reserve + 1, null, -1, NaN])("checks the space reported at failure: %s", async (bytes) => {
  const disk = noteDisk("home");
  await disk.list();
  mockFs.space = () => bytes;
  mockFs.denied = true;
  await expect(disk.write("a.json", "words")).rejects.toThrow("Couldn't save on this phone");
  expect(mockFs.files.has("doc/notes/reserve")).toBe(bytes !== reserve - 1);
});

it("still recognizes a full disk when the space lookup throws", async () => {
  const disk = noteDisk("home");
  await disk.list();
  mockFs.space = () => {
    throw new Error("unknown");
  };
  mockFs.denied = true;
  await expect(disk.write("a.json", "words")).rejects.toThrow("Couldn't save on this phone");
  expect(mockFs.files.has("doc/notes/reserve")).toBe(true);
  mockFs.denied = false;
  fill();
  await disk.write("a.json", "words");
  expect(await disk.read("a.json")).toBe("words");
});

it("says so when the phone is full again while the reserve is gone, and keeps the words written before", async () => {
  const n = open({ store: new NoteStore(noteDisk("home")), link: undefined });
  await n.store.list();
  await n.session.start();
  fill();
  n.type(T("Plan", "kept"));
  await n.session.flush();
  expect(mockFs.files.has("doc/notes/reserve")).toBe(false);
  fill();
  n.type(T("Plan", "kept, and not kept"));
  await expect(n.session.flush()).rejects.toThrow("Couldn't save on this phone");
  expect(n.session.state.status).toBe("failed");
  expect(n.store.unwritten("n1")).toBe(true);
  expect((await new NoteStore(noteDisk("home")).get("n1"))?.text.body).toBe("kept");
  // Room again: the same words are written, and the reserve is there for the next time.
  mockFs.capacity += 8 * reserve;
  await n.session.flush();
  expect(n.store.unwritten("n1")).toBe(false);
  expect(mockFs.files.get("doc/notes/reserve")).toHaveLength(reserve);
});
