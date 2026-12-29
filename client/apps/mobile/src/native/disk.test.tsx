import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { sourceDisk } from "./disk";

/** The phone's files by path, and the links a download can fetch. */
const mockFiles = new Map<string, string>();
const mockRemote: Record<string, string> = {};
/** While set, a write or a download waits for it before its bytes land. */
const mockHold: { until?: Promise<void> } = {};
/** While set, a rename to this name fails, as when the system stops the app or the phone is full. */
const mockRefuse: { rename?: string } = {};
/** While set, the app stops after this many more changes to the disk: every later one fails. */
const mockStop: { after?: number } = {};

function mockJoin(parts: (string | { uri: string })[]) {
  return parts.map((p) => (typeof p === "string" ? p : p.uri)).join("/");
}

/** The folder class; it lists its files as the given file class. */
function mockDirectoryOf(File: new (uri: string) => { uri: string }) {
  return class Directory {
    uri: string;
    constructor(...parts: (string | { uri: string })[]) {
      this.uri = mockJoin(parts);
    }
    get exists() {
      return mockFiles.has(`${this.uri}/`);
    }
    create() {
      mockFiles.set(`${this.uri}/`, "");
    }
    list() {
      const inside = [...mockFiles.keys()].filter((k) => k.startsWith(`${this.uri}/`) && k !== `${this.uri}/`);
      const own = inside.filter(
        (k) =>
          !k
            .slice(this.uri.length + 1)
            .replace(/\/$/, "")
            .includes("/"),
      );
      return own.map((k) => (k.endsWith("/") ? new Directory(k.slice(0, -1)) : new File(k)));
    }
    delete() {
      for (const k of [...mockFiles.keys()]) if (k.startsWith(`${this.uri}/`)) mockFiles.delete(k);
    }
  };
}

jest.mock("expo-file-system", () => {
  const change = (make: () => void) => {
    if (mockStop.after === 0) throw new Error("the app stopped");
    if (mockStop.after !== undefined) mockStop.after--;
    make();
  };
  /** As on Android 7: a copy can be cut short, and a rename is a copy and then a delete. */
  const copyBytes = (from: string, to: string) => {
    const bytes = mockFiles.get(from) ?? "";
    change(() => mockFiles.set(to, bytes.slice(0, bytes.length / 2)));
    change(() => mockFiles.set(to, bytes));
  };
  class File {
    uri: string;
    constructor(...parts: (string | { uri: string })[]) {
      this.uri = mockJoin(parts);
    }
    get name() {
      return this.uri.slice(this.uri.lastIndexOf("/") + 1);
    }
    get exists() {
      return mockFiles.has(this.uri);
    }
    get size() {
      return (mockFiles.get(this.uri) ?? "").length;
    }
    get modificationTime() {
      return 1;
    }
    async text() {
      return mockFiles.get(this.uri) ?? "";
    }
    async base64() {
      return btoa(mockFiles.get(this.uri) ?? "");
    }
    async write(given: string, as?: { encoding: string }) {
      const text = as ? atob(given) : given;
      await mockHold.until;
      change(() => mockFiles.set(this.uri, text.slice(0, text.length / 2)));
      change(() => mockFiles.set(this.uri, text));
    }
    delete() {
      change(() => mockFiles.delete(this.uri));
    }
    async copy(to: File) {
      if (mockFiles.has(to.uri)) throw new Error("destination already exists");
      mockFiles.set(to.uri, mockFiles.get(this.uri) ?? "");
    }
    rename(name: string) {
      const to = `${this.uri.slice(0, this.uri.lastIndexOf("/"))}/${name}`;
      if (!mockFiles.has(this.uri)) throw new Error("source does not exist");
      if (mockRefuse.rename === name) {
        mockRefuse.rename = undefined;
        throw new Error("rename failed");
      }
      if (mockFiles.has(to)) throw new Error("destination already exists");
      copyBytes(this.uri, to);
      this.delete();
      this.uri = to;
    }
    static async downloadFileAsync(url: string, dest: File) {
      await mockHold.until;
      // As on Android: what arrived before a failure stays in the file.
      mockFiles.set(dest.uri, (mockRemote[url] ?? "half").slice(0, mockRemote[url] ? undefined : 4));
      if (mockRemote[url] === undefined) throw new Error("UnableToDownload");
      return dest;
    }
  }
  return { Directory: mockDirectoryOf(File), File, Paths: { cache: { uri: "file:///cache" } } };
});

const HOME = "file:///cache/offline/s-cz.test_8443-9b829881";

describe("a source's kept files on the phone", () => {
  beforeEach(() => {
    mockFiles.clear();
    mockRefuse.rename = undefined;
    mockStop.after = undefined;
    mockRemote["https://files.test/a"] = "image bytes";
  });

  it("keeps each source in its own folder of the cache, whatever its address", async () => {
    await sourceDisk("cz.test:8443").write("library.json", "{}");
    await sourceDisk("../../etc").write("library.json", "{}");
    expect([...mockFiles.keys()].filter((k) => !k.endsWith("/"))).toEqual([
      `${HOME}/library.json`,
      "file:///cache/offline/s-.._.._etc-cb7d5d3f/library.json",
    ]);
  });

  it("gives two sources their own folders when their addresses differ only in what a folder name can't hold", async () => {
    await sourceDisk("cz.test:8443").write("library.json", "one");
    await sourceDisk("cz.test_8443").write("library.json", "two");
    expect(await sourceDisk("cz.test:8443").read("library.json")).toBe("one");
    expect(await sourceDisk("cz.test_8443").read("library.json")).toBe("two");
  });

  it("reads back what it wrote, as text and as base64, and has nothing for a file never written", async () => {
    const disk = sourceDisk("cz.test:8443");
    expect(await disk.read("viewer.js")).toBeUndefined();
    expect(await disk.base64("viewer.js")).toBeUndefined();
    expect(await disk.list()).toEqual([]);
    await disk.write("viewer.js", "v1");
    await disk.write("viewer.js", "v2");
    expect(await disk.read("viewer.js")).toBe("v2");
    expect(await disk.base64("viewer.js")).toBe(btoa("v2"));
    expect(await disk.list()).toEqual([{ name: "viewer.js", size: 2, at: 1 }]);
  });

  it("writes bytes given as base64", async () => {
    const disk = sourceDisk("cz.test:8443");
    await disk.write("t-a", btoa("webp"), "base64");
    expect(await disk.base64("t-a")).toBe(btoa("webp"));
    expect(await disk.read("t-a")).toBe("webp");
  });

  it("downloads a file under its name and tells its size", async () => {
    const disk = sourceDisk("cz.test:8443");
    expect(await disk.download("https://files.test/a", "f-a")).toBe(11);
    expect(await disk.read("f-a")).toBe("image bytes");
  });

  it("copies a file under the name another app should see, one copy at a time, and lists no copy as a kept file", async () => {
    const disk = sourceDisk("cz.test:8443");
    expect(await disk.copyAs("f-a", "notes.pdf")).toBeUndefined();
    await disk.write("f-a", "%PDF-a");
    await disk.write("f-b", "%PDF-b");
    expect(await disk.copyAs("f-a", "notes.pdf")).toBe(`${HOME}/open/notes.pdf`);
    expect(await disk.copyAs("f-b", "notes.pdf")).toBe(`${HOME}/open/notes.pdf`);
    expect(mockFiles.get(`${HOME}/open/notes.pdf`)).toBe("%PDF-b");
    expect(await disk.copyAs("f-a", "plan.pdf")).toBe(`${HOME}/open/plan.pdf`);
    expect([...mockFiles.keys()].filter((k) => k.startsWith(`${HOME}/open/`) && !k.endsWith("/"))).toEqual([`${HOME}/open/plan.pdf`]);
    expect((await disk.list()).map((e) => e.name)).toEqual(["f-a", "f-b"]);
    await disk.clear();
    expect([...mockFiles.keys()].filter((k) => k.startsWith(HOME))).toEqual([]);
  });

  it("never shows a download cut short as the file", async () => {
    const disk = sourceDisk("cz.test:8443");
    await expect(disk.download("https://files.test/gone", "f-b")).rejects.toThrow("UnableToDownload");
    expect(await disk.read("f-b")).toBeUndefined();
    mockRemote["https://files.test/gone"] = "whole";
    expect(await disk.download("https://files.test/gone", "f-b")).toBe(5);
    delete mockRemote["https://files.test/gone"];
  });

  it("removes one file, and everything of the source on clear, leaving other sources alone", async () => {
    const disk = sourceDisk("cz.test:8443");
    const other = sourceDisk("other.test");
    await disk.write("a.json", "1");
    await disk.write("b.json", "2");
    await other.write("a.json", "3");
    await disk.remove("a.json");
    await disk.remove("never.json");
    expect((await disk.list()).map((e) => e.name)).toEqual(["b.json"]);
    await disk.clear();
    await disk.clear();
    expect(await disk.list()).toEqual([]);
    expect(await other.read("a.json")).toBe("3");
  });

  it("leaves nothing behind when the files are cleared with a write and a download still going", async () => {
    const disk = sourceDisk("cz.test:8443");
    await disk.write("viewer.js", "v1");
    let go = () => {};
    mockHold.until = new Promise<void>((resolve) => (go = resolve));
    const write = disk.write("library.json", "{}");
    const download = disk.download("https://files.test/a", "f-a");
    const cutShort = disk.download("https://files.test/gone", "f-b");
    // Another disk of the same source clears, as sign-out does.
    await sourceDisk("cz.test:8443").clear();
    go();
    mockHold.until = undefined;
    await expect(write).rejects.toThrow("cleared");
    await expect(download).rejects.toThrow("cleared");
    await expect(cutShort).rejects.toThrow("cleared");
    expect([...mockFiles.keys()]).toEqual([]);
  });

  it("writes nothing more through a disk opened before a clear; one opened after starts empty and keeps", async () => {
    const before = sourceDisk("cz.test:8443");
    const other = sourceDisk("other.test");
    await before.clear();
    await expect(before.write("library.json", "{}")).rejects.toThrow("cleared");
    await expect(before.download("https://files.test/a", "f-a")).rejects.toThrow("cleared");
    expect([...mockFiles.keys()]).toEqual([]);
    const after = sourceDisk("cz.test:8443");
    await after.write("library.json", "{}");
    await other.write("library.json", "{}");
    expect(await after.read("library.json")).toBe("{}");
    expect(await other.read("library.json")).toBe("{}");
  });

  it("keeps the newest of two saves of one file at once, also from two disks of the source", async () => {
    const one = sourceDisk("cz.test:8443");
    const two = sourceDisk("cz.test:8443");
    await one.write("library.json", "good");
    let go = () => {};
    mockHold.until = new Promise<void>((resolve) => (go = resolve));
    const first = one.write("library.json", "first");
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    // The second would finish before the first.
    mockHold.until = undefined;
    const second = two.write("library.json", "second");
    expect(await one.read("library.json")).toBe("good");
    go();
    await Promise.all([first, second]);
    expect(await one.read("library.json")).toBe("second");
    expect((await one.list()).map((e) => e.name)).toEqual(["library.json"]);
  });

  it("saves again after a save that failed", async () => {
    const disk = sourceDisk("cz.test:8443");
    await disk.write("library.json", "good");
    mockRefuse.rename = "library.json.new";
    const failed = disk.write("library.json", "lost");
    const next = disk.write("library.json", "next");
    await expect(failed).rejects.toThrow("rename failed");
    await next;
    expect(await disk.read("library.json")).toBe("next");
  });

  it("still has the last good file when the new one can't be put in place", async () => {
    const disk = sourceDisk("cz.test:8443");
    await disk.write("library.json", "good");
    mockRefuse.rename = "library.json.new";
    await expect(disk.write("library.json", "new")).rejects.toThrow("rename failed");
    expect(await disk.read("library.json")).toBe("good");
    // Refused at the last step, the new one is whole already and is what reads.
    mockRefuse.rename = "library.json";
    await disk.write("library.json", "new");
    expect(await disk.read("library.json")).toBe("new");
  });

  it("has a whole file, the old or the new one, wherever the app stops while replacing it", async () => {
    const disk = sourceDisk("cz.test:8443");
    const read = new Set<string | undefined>();
    let stopped = true;
    for (let after = 0; stopped; after++) {
      mockFiles.clear();
      await disk.write("library.json", "the last good one");
      mockStop.after = after;
      await disk.write("library.json", "the new one").catch(() => undefined);
      stopped = mockStop.after === 0;
      mockStop.after = undefined;
      const got = await disk.read("library.json");
      expect(["the last good one", "the new one"]).toContain(got);
      read.add(got);
      await disk.write("library.json", "one more");
      expect(await disk.read("library.json")).toBe("one more");
      expect((await disk.list()).map((e) => e.name)).toEqual(["library.json"]);
    }
    expect(read.size).toBe(2);
  });

  it("removes a file with what an interrupted replace left of it", async () => {
    const disk = sourceDisk("cz.test:8443");
    await disk.write("library.json", "good");
    mockFiles.set(`${HOME}/library.json.new`, "newer");
    await disk.remove("library.json");
    expect(await disk.read("library.json")).toBeUndefined();
  });

  it("gives up on a download that hangs, so the next one of the file can start", async () => {
    jest.useFakeTimers();
    try {
      const disk = sourceDisk("cz.test:8443");
      mockHold.until = new Promise<void>(() => undefined);
      const hung = expect(disk.download("https://files.test/a", "f-a")).rejects.toThrow("Can't reach");
      await jest.advanceTimersByTimeAsync(10 * 60_000);
      mockHold.until = undefined;
      await hung;
      expect(await disk.download("https://files.test/a", "f-a")).toBe(11);
    } finally {
      mockHold.until = undefined;
      jest.useRealTimers();
    }
  });

  it("keeps what a new sign-in writes while a write of the one before is still going", async () => {
    const before = sourceDisk("cz.test:8443");
    let go = () => {};
    mockHold.until = new Promise<void>((resolve) => (go = resolve));
    const late = before.write("library.json", "theirs");
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
    await before.clear();
    const after = sourceDisk("cz.test:8443");
    const mine = after.write("library.json", "mine");
    await Promise.resolve();
    go();
    mockHold.until = undefined;
    await expect(late).rejects.toThrow("cleared");
    await mine;
    expect(await after.read("library.json")).toBe("mine");
  });
});
