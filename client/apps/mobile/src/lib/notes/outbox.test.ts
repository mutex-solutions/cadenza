import { describe, expect, it } from "vitest";
import type { DraftText } from "@cadenza/app-state";
import { memoryDisk } from "../../test/noteDisk";
import { sendWaiting, type OutboxLink } from "./outbox";
import { NoteStore, type NoteRecord } from "./store";

const away = (e: unknown) => e instanceof Error && e.message === "no network";

const T = (title: string, body = ""): DraftText => ({ title, body, files: [] });
const note = (key: string, o: Partial<NoteRecord> = {}): NoteRecord => ({
  key,
  text: T(key, "text"),
  updatedAt: 1,
  unsent: true,
  state: {},
  ...o,
});

function setup(records: NoteRecord[]) {
  const store = new NoteStore(memoryDisk());
  const calls: string[] = [];
  const server = { down: false, merged: undefined as DraftText | undefined };
  // As the server does it: the first save gives a new note its draft, and only the keep its place in the library.
  const link = (record: NoteRecord): OutboxLink => {
    let draftId: string | undefined;
    let artifactId: string | undefined;
    return {
      get artifactId() {
        return artifactId;
      },
      async save(mine) {
        if (server.down) throw new Error("no network");
        calls.push(`save ${record.key}`);
        draftId = `d-${record.key}`;
        return { text: server.merged ?? mine };
      },
      shown: () => undefined,
      async keep() {
        calls.push(`keep ${record.key}`);
        artifactId = `art-${record.key}`;
      },
      snapshot: (next) => ({ draftId, ...(next && { next }) }),
    };
  };
  return { store, calls, server, link, ready: Promise.all(records.map((r) => store.put(r))) };
}

describe("sendWaiting", () => {
  it("sends what waits, oldest first, and has it kept as a version", async () => {
    const s = setup([note("b", { updatedAt: 2 }), note("a", { updatedAt: 1 }), note("sent", { unsent: false })]);
    await s.ready;
    expect(await sendWaiting(s.store, { open: () => false, link: s.link, away })).toBe(2);
    expect(s.calls).toEqual(["save a", "keep a", "save b", "keep b"]);
    expect(await s.store.get("a")).toMatchObject({ unsent: false, artifactId: "art-a", draftId: "d-a", state: { draftId: "d-a" } });
  });

  it("rechecks a note closed while the previous one was being sent", async () => {
    const s = setup([note("a"), note("b", { updatedAt: 2 })]);
    await s.ready;
    const link = (r: NoteRecord) => {
      const l = s.link(r);
      return {
        ...l,
        save: async (text: DraftText) => {
          if (r.key === "a") await s.store.put(note("b", { closed: true }));
          return l.save(text);
        },
      };
    };
    await sendWaiting(s.store, { open: () => false, link, away });
    expect(s.calls).toEqual(["save a", "keep a"]);
  });

  it("leaves a note that is open to its page", async () => {
    const s = setup([note("a"), note("b")]);
    await s.ready;
    expect(await sendWaiting(s.store, { open: (k) => k === "a", link: s.link, away })).toBe(1);
    expect(s.calls).toEqual(["save b", "keep b"]);
    expect((await s.store.get("a"))?.unsent).toBe(true);
  });

  it("keeps everything waiting while the source is away", async () => {
    const s = setup([note("a"), note("b")]);
    await s.ready;
    s.server.down = true;
    expect(await sendWaiting(s.store, { open: () => false, link: s.link, away })).toBe(0);
    expect((await s.store.list()).every((r) => r.unsent)).toBe(true);
  });

  it("begins with the note after the one the last round ended at, and with the oldest when that one is gone", async () => {
    const s = setup(["a", "b", "c"].map((key, i) => note(key, { updatedAt: i })));
    await s.ready;
    s.server.down = true;
    const asked: string[] = [];
    const round = (after?: string) =>
      sendWaiting(s.store, { open: () => false, link: s.link, away, after, refused: (_, key) => void asked.push(key) });
    for (const after of [undefined, "a", "b", "c", "gone"]) await round(after);
    expect(asked).toEqual(["a", "b", "c", "a", "a"]);
  });

  it("takes the text the source answers with: lines written elsewhere are in it", async () => {
    const s = setup([note("a")]);
    await s.ready;
    s.server.merged = T("a", "text\ntheirs");
    await sendWaiting(s.store, { open: () => false, link: s.link, away });
    expect((await s.store.get("a"))?.text.body).toBe("text\ntheirs");
  });

  it("leaves a note that is being moved, and one changed while it was sent", async () => {
    const s = setup([note("moving", { moving: {} }), note("a")]);
    await s.ready;
    const link = (r: NoteRecord): OutboxLink => ({
      ...s.link(r),
      async save(mine) {
        await s.store.put({ ...r, text: T("a", "newer"), updatedAt: 9 });
        return { text: mine };
      },
    });
    expect(await sendWaiting(s.store, { open: () => false, link, away })).toBe(0);
    expect(await s.store.get("a")).toMatchObject({ text: { body: "newer" }, unsent: true });
    expect(s.calls).toEqual([]);
  });

  it("keeps a note its owner closed to you, says so in its file, and tries it no more", async () => {
    const s = setup([note("a", { artifactId: "t1" }), note("b", { updatedAt: 2 })]);
    await s.ready;
    let tries = 0;
    const link = (r: NoteRecord): OutboxLink => ({
      ...s.link(r),
      artifactId: undefined,
      save: async (mine) => {
        if (r.key !== "a") return { text: mine };
        tries++;
        throw new Error("closed");
      },
    });
    const closed = (e: unknown) => e instanceof Error && e.message === "closed";
    expect(await sendWaiting(s.store, { open: () => false, link, away, closed })).toBe(1);
    expect(await s.store.get("a")).toMatchObject({ unsent: true, closed: true, text: T("a", "text") });
    await sendWaiting(s.store, { open: () => false, link, away, closed });
    expect(tries).toBe(1);
  });

  it("keeps refused words when the disk is full at the refusal, and the next start hears of it again", async () => {
    const disk = memoryDisk();
    const store = new NoteStore(disk);
    await store.put(note("a", { artifactId: "t1" }));
    const link = (r: NoteRecord): OutboxLink => ({
      ...setup([]).link(r),
      artifactId: "t1",
      owner: { handle: "lea", name: "Lea" },
      async save() {
        // Only the first disk is full: the app starts again on one with room.
        disk.write = async () => {
          throw new Error("full");
        };
        throw new Error("closed");
      },
    });
    const closed = (e: unknown) => e instanceof Error && e.message === "closed";
    await sendWaiting(store, { open: () => false, link, away, closed });
    const restarted = new NoteStore(memoryDisk(disk.files));
    expect(await sendWaiting(restarted, { open: () => false, link, away, closed })).toBe(0);
    expect(await restarted.get("a")).toMatchObject({ unsent: true, closed: true, text: T("a", "text") });
  });

  it("resumes a shared save after a connection failure and restart", async () => {
    const disk = memoryDisk();
    const store = new NoteStore(disk);
    await store.put(note("a", { artifactId: "t1" }));
    const s = setup([]);
    const link = (r: NoteRecord) => ({ ...s.link(r), owner: { handle: "lea", name: "Lea" } });
    s.server.down = true;
    await sendWaiting(store, { open: () => false, link, away });
    s.server.down = false;
    await sendWaiting(new NoteStore(memoryDisk(disk.files)), { open: () => false, link, away });
    expect(s.calls).toEqual(["save a", "keep a"]);
  });

  it("sends the others when the source refuses one, or one waits for the person's choice", async () => {
    const s = setup([note("refused", { updatedAt: 1 }), note("b", { updatedAt: 2 })]);
    await s.ready;
    const link = (r: NoteRecord): OutboxLink => {
      const l = s.link(r);
      return r.key === "b" ? l : { ...l, artifactId: undefined, save: async () => Promise.reject(new Error("Body is too long")) };
    };
    expect(await sendWaiting(s.store, { open: () => false, link, away })).toBe(1);
    expect(s.calls).toEqual(["save b", "keep b"]);
    expect((await s.store.get("refused"))?.unsent).toBe(true);
  });

  it("writes down, before a note goes out, which text may be on the source", async () => {
    const s = setup([note("a")]);
    await s.ready;
    s.server.down = true;
    await sendWaiting(s.store, { open: () => false, link: s.link, away });
    expect((await s.store.get("a"))?.state).toEqual({ draftId: undefined, next: T("a", "text") });
  });

  it("puts nothing back for a person who signed out while a note was on its way", async () => {
    const s = setup([note("a")]);
    await s.ready;
    const link = (r: NoteRecord): OutboxLink => ({
      ...s.link(r),
      artifactId: undefined,
      async save(mine) {
        await s.store.clear();
        return { text: mine };
      },
    });
    expect(await sendWaiting(s.store, { open: () => false, link, away })).toBe(0);
    expect(await s.store.list()).toEqual([]);
  });
});
