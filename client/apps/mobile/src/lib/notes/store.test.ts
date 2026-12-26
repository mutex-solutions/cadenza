import { describe, expect, it } from "vitest";
import { memoryDisk } from "../../test/noteDisk";
import { newNoteKey, NoteStore, Notes, PHONE, type NoteRecord } from "./store";

const note = (key: string, body: string, more: Partial<NoteRecord> = {}): NoteRecord => ({
  key,
  text: { title: "T", body, files: [] },
  updatedAt: 1,
  ...more,
});

describe("notes kept on the phone", () => {
  it("are there again after the app was closed", async () => {
    const disk = memoryDisk();
    await new NoteStore(disk).put(note("n1", "typed offline", { unsent: true, state: { newId: "x" } }));
    const again = new NoteStore(disk);
    expect(await again.get("n1")).toEqual(note("n1", "typed offline", { unsent: true, state: { newId: "x" } }));
  });

  it("lists the note changed last first and finds a note by the server's ids", async () => {
    const s = new NoteStore(memoryDisk());
    await s.put(note("n1", "a", { updatedAt: 5, artifactId: "art1" }));
    await s.put(note("n2", "b", { updatedAt: 9, draftId: "d2" }));
    expect((await s.list()).map((r) => r.key)).toEqual(["n2", "n1"]);
    expect((await s.find({ artifactId: "art1" }))?.key).toBe("n1");
    expect((await s.find({ draftId: "d2" }))?.key).toBe("n2");
    expect(await s.find({ artifactId: "other" })).toBeUndefined();
    expect(await s.find({})).toBeUndefined();
  });

  it("keeps the newest text when two writes of one note overlap", async () => {
    const disk = memoryDisk();
    const s = new NoteStore(disk);
    let free = () => {};
    disk.hold = new Promise((r) => (free = r));
    const first = s.put(note("n1", "older"));
    const second = s.put(note("n1", "newer"));
    free();
    await Promise.all([first, second]);
    expect(JSON.parse(disk.files.get("n1.json") ?? "{}").text.body).toBe("newer");
  });

  it("skips a file it can't read and leaves it on the phone", async () => {
    const disk = memoryDisk(
      new Map([
        ["bad.json", "{not json"],
        ["other.txt", "x"],
        ["n1.json", JSON.stringify(note("n1", "ok"))],
      ]),
    );
    const s = new NoteStore(disk);
    expect((await s.list()).map((r) => r.key)).toEqual(["n1"]);
    expect(disk.files.has("bad.json")).toBe(true);
  });

  it("refuses a name that could leave the folder", async () => {
    await expect(new NoteStore(memoryDisk()).put(note("../x", "a"))).rejects.toThrow();
  });

  it("tells who listens about each change", async () => {
    const s = new NoteStore(memoryDisk());
    let n = 0;
    const stop = s.subscribe(() => n++);
    await s.put(note("n1", "a"));
    await s.remove("n1");
    stop();
    await s.put(note("n2", "a"));
    expect(n).toBe(2);
  });
});

describe("leaving a source", () => {
  it("deletes that source's notes and no other's", async () => {
    const disks = new Map<string, ReturnType<typeof memoryDisk>>();
    const notes = new Notes((place) => {
      const d = disks.get(place) ?? memoryDisk();
      disks.set(place, d);
      return d;
    });
    await notes.of("home").put(note("n1", "unsent", { unsent: true }));
    await notes.of("work").put(note("n2", "other"));
    await notes.of(PHONE).put(note("n3", "mine"));
    await notes.forget("home");
    await notes.forget(PHONE);
    expect(await notes.of("home").list()).toEqual([]);
    expect(disks.get("home")?.files.size).toBe(0);
    expect((await notes.of("work").list()).length).toBe(1);
    expect((await notes.of(PHONE).list()).length).toBe(1);
  });

  it("does not bring back a note whose write was still on its way", async () => {
    const disk = memoryDisk();
    const s = new NoteStore(disk);
    let free = () => {};
    disk.hold = new Promise((r) => (free = r));
    const writing = s.put(note("n1", "theirs"));
    const clearing = s.clear();
    free();
    await Promise.all([writing, clearing]);
    expect(disk.files.size).toBe(0);
    expect(await s.list()).toEqual([]);
  });
});

describe("a phone that fails for a moment", () => {
  it("knows that it could not read a note or the folder, and reads it when asked again", async () => {
    for (const broken of ["read", "list"] as const) {
      const disk = memoryDisk(new Map([["n1.json", JSON.stringify(note("n1", "typed offline", { unsent: true }))]]));
      const works = disk[broken];
      Object.assign(disk, { [broken]: () => Promise.reject(new Error("busy")) });
      const s = new NoteStore(disk);
      expect(await s.list()).toEqual([]);
      expect(await s.readable()).toBe(false);
      Object.assign(disk, { [broken]: works });
      expect(await s.readable()).toBe(true);
      expect((await s.list()).map((r) => r.text.body)).toEqual(["typed offline"]);
    }
  });

  it("says so when it can't delete a source's notes, and still has them", async () => {
    const disk = memoryDisk();
    const notes = new Notes(() => disk);
    await notes.of("home").put(note("n1", "theirs", { unsent: true }));
    const works = disk.clear;
    disk.clear = () => Promise.reject(new Error("busy"));
    await expect(notes.forget("home")).rejects.toThrow("busy");
    expect(await notes.of("home").readable()).toBe(true);
    expect(await notes.of("home").list()).toHaveLength(1);
    disk.clear = works;
    await notes.forget("home");
    expect(disk.files.size).toBe(0);
  });

  it("keeps a note written while the place is being emptied", async () => {
    const disk = memoryDisk();
    const s = new NoteStore(disk);
    await s.put(note("n1", "before"));
    const works = disk.clear;
    let free = () => {};
    const held = new Promise<void>((r) => (free = r));
    disk.clear = async () => {
      await held;
      await works();
    };
    const clearing = s.clear();
    const writing = s.put(note("n2", "after"));
    // The write has every chance to come before the folder goes.
    await new Promise((r) => setTimeout(r, 0));
    free();
    await Promise.all([clearing, writing]);
    expect([...disk.files.keys()]).toEqual(["n2.json"]);
  });
});

describe("a new note's name", () => {
  it("is made of the phone's random bytes", () => {
    expect(newNoteKey((n) => new Uint8Array(n).fill(171))).toBe("n" + "ab".repeat(12));
  });
});

it("a note written under another sign-in is never shown and goes with the sign-out; one that names none stays", async () => {
  const disk = memoryDisk(new Map([["n0.json", JSON.stringify(note("n0", "from the version before"))]]));
  await new NoteStore(disk, async () => "ana-1").put(note("n1", "Ana's"));
  const seen = async (signIn: string | undefined) => (await new NoteStore(disk, async () => signIn).list()).map((r) => r.key).sort();
  // Not known who is signed in: only what names nobody is shown, and nothing is thrown away.
  expect(await seen(undefined)).toEqual(["n0"]);
  expect(await seen("ana-1")).toEqual(["n0", "n1"]);
  expect(await seen("ben-1")).toEqual(["n0"]);
  // Reading deletes nothing.
  expect([...disk.files.keys()].sort()).toEqual(["n0.json", "n1.json"]);
  await new NoteStore(disk, async () => "ben-1").clear();
  expect([...disk.files.keys()]).toEqual([]);
});

it.each(["removed", "replaced"])("a file that is written at the moment it is %s as it was keeps what was written", async (how) => {
  const disk = memoryDisk();
  const store = new NoteStore(disk);
  await store.put(note("n1", "sent"));
  const kept = (await store.get("n1"))!;
  const asked = how === "removed" ? store.removeKept(kept) : store.replace(kept, note("n1", "older"));
  await Promise.all([asked, store.put(note("n1", "typed since"))]);
  expect((await store.get("n1"))?.text.body).toBe("typed since");
  expect(disk.files.get("n1.json")).toContain("typed since");
});

it.each(["fails", "gives nothing"])(
  "a note that names a sign-in waits while reading who is signed in %s, and is not written over",
  async (how) => {
    const disk = memoryDisk();
    await new NoteStore(disk, async () => "ana-1").put(note("n1", "Ana's"));
    let busy = true;
    const store = new NoteStore(disk, async () => {
      if (!busy) return "ana-1";
      if (how === "fails") throw new Error("busy");
      return null;
    });
    expect(await store.list()).toEqual([]);
    expect(await store.readable()).toBe(false);
    await expect(store.put(note("n1", "other"))).rejects.toThrow("can't read this note");
    await expect(store.remove("n1")).rejects.toThrow("can't read this note");
    expect(disk.files.get("n1.json")).toContain("Ana's");
    // Another note is kept all the same.
    await store.put(note("n2", "new"));
    let heard = 0;
    store.subscribe(() => heard++);
    busy = false;
    expect((await store.list()).map((r) => r.text.body).sort()).toEqual(["Ana's", "new"]);
    expect(heard).toBe(1);
    expect(await store.readable()).toBe(true);
  },
);
