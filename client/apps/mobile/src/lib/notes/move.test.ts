import { describe, expect, it } from "vitest";
import type { DraftText } from "@cadenza/app-state";
import { moveToSource, moveWords, type MoveLink, type MoveTo } from "./move";
import { NoteStore, type NoteRecord } from "./store";
import { memoryDisk } from "../../test/noteDisk";

const text: DraftText = { title: "Private", body: "thought", files: [] };
const record: NoteRecord = { key: "n1", text, updatedAt: 5, versions: [{ at: 1, text }] };

/** A source that knows notes by the id the phone made. */
function source() {
  const there = new Map<string, { text: DraftText; onlyYou: boolean; kept?: boolean }>();
  const s = {
    there,
    made: 0,
    /** The note arrives, and its answer is lost. */
    fail: false,
    /** What happens while the source takes the note. */
    during: async () => {},
    link(to: MoveTo, state?: unknown): MoveLink {
      const newId = (state as { newId?: string } | undefined)?.newId ?? `id${++s.made}`;
      const link = {
        artifactId: undefined as string | undefined,
        snapshot: () => ({ newId }),
        sending: () => ({ newId }),
        async save(mine: DraftText) {
          there.set(newId, { text: mine, onlyYou: there.get(newId)?.onlyYou ?? to.onlyYou });
          await s.during();
          if (s.fail) throw new Error("The answer was lost.");
          return { text: mine };
        },
        async keep() {
          there.get(newId)!.kept = true;
          link.artifactId = `art-${newId}`;
        },
        async takeBack() {
          if (there.get(newId)?.kept) return "something" as const;
          there.delete(newId);
          return "nothing" as const;
        },
      };
      return link;
    },
  };
  return s;
}

/** The phone with one note, and two sources to move it to. */
async function phone() {
  const from = new NoteStore(memoryDisk());
  const to = new NoteStore(memoryDisk());
  const sources: Record<string, ReturnType<typeof source>> = { a: source(), b: source() };
  await from.put(record);
  const typed: DraftText[] = [];
  const move = (place: string, onlyYou: boolean) =>
    moveToSource(
      "n1",
      { place, onlyYou },
      {
        from,
        at: (p) => (p === place ? to : new NoteStore(memoryDisk())),
        link: (at, state) => sources[at.place]?.link(at, state),
        nameOf: (p) => p.toUpperCase(),
        // What waits in the editor goes into the file, as the note's page does it.
        settle: async () => {
          const next = typed.pop();
          if (next) await from.put({ ...(await from.get("n1"))!, text: next });
        },
      },
    );
  return { from, to, a: sources.a!, b: sources.b!, sources, typed, move };
}

describe("moving a note from this phone to a source", () => {
  it("puts it on the source, then takes it off the phone's own notes", async () => {
    const p = await phone();
    expect(await p.move("a", true)).toBeUndefined();
    expect([...p.a.there.values()]).toEqual([{ text, onlyYou: true, kept: true }]);
    expect(await p.from.list()).toEqual([]);
    const there = await p.to.get("n1");
    expect(there).toMatchObject({ text, unsent: false, artifactId: "art-id1", state: { newId: "id1" } });
    expect(there?.versions).toBeUndefined();
    expect(there?.moving).toBeUndefined();
  });

  it("keeps the note on the phone when the source's answer is lost, and a second try makes no second note", async () => {
    const p = await phone();
    p.a.fail = true;
    await expect(p.move("a", false)).rejects.toThrow("lost");
    expect((await p.from.get("n1"))?.text).toEqual(text);
    expect(await p.to.list()).toEqual([]);
    p.a.fail = false;
    await p.move("a", false);
    expect([...p.a.there.entries()]).toEqual([["id1", { text, onlyYou: false, kept: true }]]);
    expect(await p.from.list()).toEqual([]);
  });

  it("goes as Only you when the second try says so, and what the first one left is taken back", async () => {
    const p = await phone();
    p.a.fail = true;
    await expect(p.move("a", false)).rejects.toThrow("lost");
    p.a.fail = false;
    await p.move("a", true);
    expect([...p.a.there.values()]).toEqual([{ text, onlyYou: true, kept: true }]);
  });

  it("goes to another source with that try's own choice, and leaves nothing on the first", async () => {
    const p = await phone();
    p.a.fail = true;
    await expect(p.move("a", false)).rejects.toThrow("lost");
    await p.move("b", true);
    expect([...p.b.there.values()]).toEqual([{ text, onlyYou: true, kept: true }]);
    expect([...p.a.there.values()]).toEqual([]);
  });

  it("does not go elsewhere while an earlier try has put it on a source for good", async () => {
    const p = await phone();
    p.a.during = async () => void (p.a.there.get("id1")!.kept = true);
    p.a.fail = true;
    await expect(p.move("a", false)).rejects.toThrow("lost");
    await expect(p.move("b", true)).rejects.toThrow("already moved this note to A");
    expect(p.b.there.size).toBe(0);
    expect(await p.from.list()).toHaveLength(1);
  });

  it("goes on when the source of an earlier try is no longer on this phone", async () => {
    const p = await phone();
    p.a.fail = true;
    await expect(p.move("a", false)).rejects.toThrow("lost");
    delete p.sources.a;
    expect(await p.move("b", true)).toBe("The note was sent. An earlier version may still be on A; look there.");
    expect(p.b.there.size).toBe(1);
  });

  it("keeps words written while it moved, and says so", async () => {
    const p = await phone();
    const more = { ...text, body: "thought, and more" };
    p.a.during = async () => void p.typed.push(more);
    await expect(p.move("a", true)).rejects.toThrow("changed while it moved");
    expect((await p.from.get("n1"))?.text).toEqual(more);
    expect(await p.to.list()).toEqual([]);
    p.a.during = async () => {};
    await p.move("a", true);
    expect([...p.a.there.values()]).toEqual([{ text: more, onlyYou: true, kept: true }]);
  });
});

it("gives nothing to the next person on the source when this one signs out while the note moves", async () => {
  const p = await phone();
  p.a.during = async () => void (await p.to.clear());
  await expect(p.move("a", true)).rejects.toThrow("signed out");
  expect(await p.to.list()).toEqual([]);
  expect((await p.from.get("n1"))?.text).toEqual(text);
});

it("begins nothing when somebody else signs in to the source before the note went out", async () => {
  const p = await phone();
  const settled = { text: { ...text, body: "thought, and more" } };
  p.typed.push(settled.text);
  const { put } = p.from;
  p.from.put = async (r) => {
    p.from.put = put;
    await p.to.clear();
    await p.from.put(r);
  };
  await expect(p.move("a", true)).rejects.toThrow("signed out");
  expect(p.a.there.size).toBe(0);
  expect(await p.from.get("n1")).toMatchObject(settled);
  expect((await p.from.get("n1"))?.moving).toBeUndefined();
});

it("keeps words written while the note's new file is written", async () => {
  const p = await phone();
  const more = { ...text, body: "thought, and more" };
  const put = p.to.put.bind(p.to);
  p.to.put = async (r) => {
    await put(r);
    p.typed.push(more);
  };
  await expect(p.move("a", true)).rejects.toThrow("changed while it moved");
  expect((await p.from.get("n1"))?.text).toEqual(more);
  p.to.put = put;
  await p.move("a", true);
  expect([...p.a.there.values()]).toEqual([{ text: more, onlyYou: true, kept: true }]);
  expect(await p.from.list()).toEqual([]);
});

it("leaves alone a copy on the source that is written in while a second try is on its way", async () => {
  const p = await phone();
  await p.to.put({ ...record, unsent: false });
  const more = { ...record, unsent: true, text: { ...text, body: "thought, and on the source" } };
  p.a.during = async () => void (await p.to.put(more));
  await expect(p.move("a", true)).rejects.toThrow("Open it there until it says Saved");
  expect(await p.to.get("n1")).toEqual(more);
  expect((await p.from.get("n1"))?.text).toEqual(text);
});

it("keeps words written while an earlier try is taken back", async () => {
  const p = await phone();
  p.a.fail = true;
  await expect(p.move("a", false)).rejects.toThrow("lost");
  const more = { ...text, body: "thought, and more" };
  const { delete: gone } = p.a.there;
  p.a.there.delete = (id) => {
    p.a.there.delete = gone;
    void p.from.get("n1").then((kept) => p.from.put({ ...kept!, text: more }));
    return gone.call(p.a.there, id);
  };
  await expect(p.move("b", true)).rejects.toThrow("changed while it moved");
  expect((await p.from.get("n1"))?.text).toEqual(more);
  expect(p.b.there.size).toBe(0);
  await p.move("b", true);
  expect([...p.b.there.values()]).toEqual([{ text: more, onlyYou: true, kept: true }]);
});

describe("what the phone says before a note moves", () => {
  it("names who will read it by the access level", () => {
    expect(moveWords("Home", 2)).toBe("On Home, your agents will see its title.");
    expect(moveWords("Home", 4)).toBe("On Home, your agents can read it.");
    expect(moveWords("Home", undefined)).toContain("as your access level says");
  });
});
