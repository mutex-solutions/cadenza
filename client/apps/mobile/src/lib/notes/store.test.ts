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

describe("a new note's name", () => {
  it("is made of the phone's random bytes", () => {
    expect(newNoteKey((n) => new Uint8Array(n).fill(171))).toBe("n" + "ab".repeat(12));
  });
});
