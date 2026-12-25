import { beforeEach, expect, it, jest } from "@jest/globals";
import { noteDisk } from "./noteDisk";

// The phone's folders, in memory: path → text for files, a set of paths for folders.
const mockFs = { files: new Map<string, string>(), dirs: new Set<string>(), failRename: false };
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
    write(text: string) {
      mockFs.files.set(this.path, text);
    }
    delete() {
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
  return { File, Directory, Paths: { document: "doc" } };
});

beforeEach(() => {
  mockFs.files.clear();
  mockFs.dirs.clear();
  mockFs.failRename = false;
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
