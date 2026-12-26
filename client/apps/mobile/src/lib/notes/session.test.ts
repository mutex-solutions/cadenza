import { describe, expect, it } from "vitest";
import { mergeNote, retryDelay, showAhead, type DraftText, type NoteSaved } from "@cadenza/app-state";
import { LOOK_AGAIN_MS, NOTE_IDLE_MS, NOTE_PAUSE_MS, NoteSession, type NoteLink, type SessionDeps, type SessionState } from "./session";
import { NoteStore, type NoteRecord } from "./store";
import { memoryDisk } from "../../test/noteDisk";

const T = (title: string, body = ""): DraftText => ({ title, body, files: [] });
class Away extends Error {}
class Gone extends Error {}
/** An older app's draft appeared; `text` is what was typed, with the latest version in it. */
class Waits extends Error {
  constructor(readonly text?: DraftText) {
    super("waits");
  }
}
/** A promise and what ends it. */
function gate(): { wait: Promise<void>; open: () => void } {
  let open = () => {};
  const wait = new Promise<void>((r) => (open = r));
  return { wait, open };
}

/** A stand-in for the note on its source: each save and read is answered by the test. */
function fakeLink(start: { text?: DraftText; old?: { text: DraftText; updatedAt: number } } = {}) {
  const calls: string[] = [];
  let revision = 0;
  /** The text the source has. */
  let there = start.text;
  /** What was given and the editor may not have yet, as the hold keeps it. */
  let ahead: Parameters<typeof showAhead>[1] | undefined;
  const give = <T extends NoteSaved>(from: DraftText, out: T): T => {
    if (JSON.stringify(from) !== JSON.stringify(out.text))
      ahead = { other: { text: "Also changed elsewhere. Yours stayed.", version: link.version }, ...out, from };
    return out;
  };
  const link = {
    artifactId: undefined as string | undefined,
    version: 0,
    calls,
    saved: [] as DraftText[],
    old: undefined as { text: DraftText; updatedAt: number } | undefined,
    usedWith: undefined as DraftText | undefined,
    /** What the next save or refresh answers; without one the server takes mine as it is. */
    answer: undefined as ((mine: DraftText) => Promise<NoteSaved & { unkept?: boolean }>) | undefined,
    async open(mine?: DraftText) {
      calls.push("open");
      if (mine) give(mine, { text: start.text ?? T("") });
      return { text: start.text ?? T(""), version: link.version, old: start.old };
    },
    async save(mine: DraftText) {
      calls.push("save");
      const full = ahead ? mergeNote(ahead.from, mine, ahead.text, ahead.unkept).text : mine;
      const out = give(mine, link.answer ? await link.answer(full) : { text: full });
      revision++;
      link.saved.push(out.text);
      there = out.text;
      link.artifactId ??= "art1";
      return out;
    },
    async refresh(mine: DraftText) {
      calls.push("refresh");
      return give(mine, link.answer ? await link.answer(mine) : { text: mine });
    },
    async show(editor: Parameters<typeof showAhead>[0]) {
      const out = ahead ? await showAhead(editor, ahead) : { shown: true };
      if (out.shown) ahead = undefined;
      return out;
    },
    async keep() {
      calls.push("keep");
    },
    has: (text: DraftText) => JSON.stringify(text) === JSON.stringify(there),
    isAbout: (e: { thread?: string }) => !!e.thread && e.thread === link.artifactId,
    async useOld(mine: DraftText) {
      calls.push("useOld");
      link.usedWith = mine;
      there = start.old?.text ?? T("");
      return give(mine, { text: there }).text;
    },
    /** What Discard answers; without one, mine goes on as it is. */
    discarded: undefined as ((mine: DraftText) => Promise<DraftText>) | undefined,
    async discardOld(mine: DraftText) {
      calls.push("discardOld");
      if (!link.discarded) return mine;
      return give(mine, {
        text: await link.discarded(mine).catch((e: unknown) => {
          if (e instanceof Waits && e.text) give(mine, { text: e.text });
          throw e;
        }),
      }).text;
    },
    snapshot: (next?: DraftText) => ({ newId: "new1", revision, draftId: revision ? "d1" : undefined, ...(next && { next }) }),
  };
  return link satisfies NoteLink;
}

function open(o: { link?: ReturnType<typeof fakeLink>; record?: NoteRecord; store?: NoteStore; resumed?: boolean } = {}) {
  const disk = memoryDisk(o.record && new Map([[`${o.record.key}.json`, JSON.stringify(o.record)]]));
  const store = o.store ?? new NoteStore(disk);
  const timers: { f: () => void; ms: number }[] = [];
  const states: SessionState[] = [];
  /** The editor's text, as the page would hold it. */
  const editor = { text: o.record?.text ?? T(""), refuse: 0, applied: [] as DraftText[] };
  let now = 1000;
  const deps: SessionDeps = {
    store,
    key: o.record?.key ?? "n1",
    link: o.link,
    record: o.record,
    resumed: o.resumed,
    apply: async (next, from) => {
      if (editor.refuse > 0 || JSON.stringify(editor.text) !== JSON.stringify(from)) {
        editor.refuse = Math.max(0, editor.refuse - 1);
        return false;
      }
      editor.text = next;
      editor.applied.push(next);
      return true;
    },
    merge: mergeNote,
    away: (e) => e instanceof Away,
    waits: (e) => (e instanceof Waits ? e : undefined),
    deleted: (e) => e instanceof Gone,
    errorText: (e) => (e instanceof Error ? e.message : String(e)),
    now: () => now++,
    setTimer: (f, ms) => {
      const t = { f, ms };
      timers.push(t);
      return t;
    },
    clearTimer: (t) => {
      const i = timers.indexOf(t as (typeof timers)[number]);
      if (i >= 0) timers.splice(i, 1);
    },
    onChange: (s) => states.push(s),
  };
  const session = new NoteSession(deps);
  /** The person types: the editor holds the text and tells the session. */
  const type = (text: DraftText) => {
    editor.text = text;
    session.typed(text);
  };
  /** The pause in typing is over. */
  const pause = async (ms = NOTE_PAUSE_MS) => {
    for (const t of timers.filter((x) => x.ms === ms)) {
      timers.splice(timers.indexOf(t), 1);
      t.f();
    }
    await settle();
  };
  const file = async (key = deps.key) => (await new NoteStore(diskOf(store)).get(key)) ?? undefined;
  return { session, store, timers, states, editor, type, pause, file, disk };
}

// The store under test and a fresh one read the same files.
const disks = new WeakMap<NoteStore, ReturnType<typeof memoryDisk>>();
function diskOf(store: NoteStore): ReturnType<typeof memoryDisk> {
  return disks.get(store) ?? (store as unknown as { disk: ReturnType<typeof memoryDisk> }).disk;
}

const settle = async () => {
  for (let i = 0; i < 20; i++) await Promise.resolve();
  await new Promise((r) => setTimeout(r, 0));
};

describe("a note on a source", () => {
  it("is written to the phone after a pause and then sent", async () => {
    const link = fakeLink();
    const n = open({ link });
    await n.session.start();
    n.type(T("Shopping", "milk"));
    expect(n.session.state.status).toBe("saving");
    expect(await n.file()).toBeUndefined();
    await n.pause();
    expect(link.saved).toEqual([T("Shopping", "milk")]);
    expect(n.session.state).toMatchObject({ status: "saved", artifactId: "art1" });
    expect(await n.file()).toMatchObject({ text: T("Shopping", "milk"), unsent: false, artifactId: "art1" });
  });

  it("is on the phone, with how to go on, before the source answers", async () => {
    const link = fakeLink();
    let answer = (_: NoteSaved) => {};
    link.answer = () => new Promise((r) => (answer = r));
    const n = open({ link });
    await n.session.start();
    n.type(T("Killed", "in the middle"));
    await n.pause();
    // The app is closed here: the save never answers.
    expect(await n.file()).toMatchObject({ text: T("Killed", "in the middle"), unsent: true, state: { newId: "new1" } });
    answer({ text: T("Killed", "in the middle") });
  });

  it("goes out once after the app was closed in the middle", async () => {
    const record: NoteRecord = { key: "n1", text: T("Killed", "in the middle"), updatedAt: 5, unsent: true, state: { newId: "new1" } };
    const link = fakeLink();
    link.answer = async (mine) => {
      link.artifactId = "art1";
      return { text: mine };
    };
    const n = open({ link, record, resumed: true });
    const states: string[] = [];
    await n.session.start();
    states.push(n.session.state.status);
    expect(link.calls).toEqual(["save"]);
    expect(n.session.state).toMatchObject({ loaded: true, text: record.text, status: "saved" });
    expect(await n.file()).toMatchObject({ unsent: false, artifactId: "art1" });
  });

  it("says Saved on this phone without a connection and sends when the source is back", async () => {
    const link = fakeLink();
    link.answer = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Offline", "text"));
    await n.pause();
    expect(n.session.state.status).toBe("onPhone");
    expect(await n.file()).toMatchObject({ unsent: true });
    link.answer = undefined;
    n.session.retry();
    await settle();
    expect(n.session.state.status).toBe("saved");
    expect(link.saved).toEqual([T("Offline", "text")]);
    expect(await n.file()).toMatchObject({ unsent: false });
  });

  it("says Not saved when the source refuses, and keeps the text on the phone", async () => {
    const link = fakeLink();
    link.answer = async () => {
      throw new Error("Text is too long.");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Long"));
    await n.pause();
    expect(n.session.state).toMatchObject({ status: "failed", error: "Text is too long." });
    expect(await n.file()).toMatchObject({ text: T("Long"), unsent: true });
  });

  it("brings an agent's version in around what is on the page and shows the strip", async () => {
    const link = fakeLink({ text: T("Plan", "one\ntwo") });
    const n = open({ link });
    await n.session.start();
    n.editor.text = T("Plan", "one\ntwo");
    const strip = { text: "Codex changed lines you were writing. Yours stayed.", action: "Show version 8", version: 8 };
    link.answer = async () => ({ text: T("Plan", "one\ntwo\nthree"), strip });
    n.session.changed();
    await settle();
    expect(link.calls).toEqual(["open", "refresh"]);
    expect(n.editor.text).toEqual(T("Plan", "one\ntwo\nthree"));
    expect(n.session.state).toMatchObject({ status: "saved", strip, text: T("Plan", "one\ntwo\nthree") });
  });

  it("loses no line when the person types on while the other version arrives", async () => {
    const link = fakeLink({ text: T("Plan", "one\ntwo") });
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one mine\ntwo"));
    // The source has an agent's line at the top by then, and the person types a line while the answer is on its way.
    link.answer = async (mine) => {
      n.type(T("Plan", "one mine\ntwo\nfour"));
      return { text: { ...mine, body: "zero\none mine\ntwo" } };
    };
    await n.pause();
    expect(n.editor.text.body).toBe("zero\none mine\ntwo\nfour");
    expect(n.session.state.strip).toBeUndefined();
    link.answer = undefined;
    await n.pause();
    expect(link.saved.at(-1)?.body).toBe("zero\none mine\ntwo\nfour");
    expect(n.session.state.status).toBe("saved");
  });

  it("says so when a line typed meanwhile is one the other version changed too", async () => {
    const link = fakeLink({ text: T("Plan", "one\ntwo") });
    link.version = 8;
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one\ntwo mine"));
    link.answer = async () => {
      n.type(T("Plan", "one typed on\ntwo mine"));
      return { text: T("Plan", "one theirs\ntwo mine") };
    };
    await n.pause();
    expect(n.editor.text.body).toBe("one typed on\ntwo mine");
    expect(n.session.state.strip).toMatchObject({ version: 8 });
  });

  it("keeps a line of another device that no version holds under mine, when both changed it", async () => {
    const link = fakeLink({ text: T("Plan", "one\ntwo") });
    const n = open({ link });
    await n.session.start();
    link.answer = async () => {
      n.type(T("Plan", "one typed on\ntwo"));
      return { text: T("Plan", "one theirs\ntwo"), unkept: true };
    };
    n.session.changed();
    await settle();
    expect(n.editor.text.body).toBe("one typed on\none theirs\ntwo");
    expect(n.session.state.strip).toBeUndefined();
  });

  it("looks again by itself when what another device wrote could not be read", async () => {
    const link = fakeLink({ text: T("Plan", "one") });
    const n = open({ link });
    await n.session.start();
    n.editor.text = T("Plan", "one");
    link.answer = async () => {
      throw new Away();
    };
    n.session.changed();
    await settle();
    link.answer = async () => ({ text: T("Plan", "one theirs") });
    await n.pause(LOOK_AGAIN_MS);
    expect(n.editor.text.body).toBe("one theirs");
  });

  it("writes down the canvas the note became when it was kept, so its library row finds the file", async () => {
    const link = fakeLink();
    link.keep = async () => {
      link.artifactId = "t9";
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Shopping", "milk"));
    await n.pause();
    await n.session.leave();
    await settle();
    expect(await n.file()).toMatchObject({ artifactId: "t9", unsent: false });
    expect(n.session.state.status).toBe("saved");
  });

  it("keeps the text as a version on the source when the person leaves, after it was sent", async () => {
    const link = fakeLink();
    const n = open({ link });
    await n.session.start();
    n.type(T("Leaving", "now"));
    await n.session.leave();
    expect(await n.file()).toMatchObject({ text: T("Leaving", "now") });
    await settle();
    expect(link.calls).toEqual(["open", "save", "keep"]);
  });

  it("asks the source to keep nothing while the text has not reached it", async () => {
    const link = fakeLink();
    link.answer = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Leaving", "offline"));
    await n.session.leave();
    await settle();
    expect(link.calls).toEqual(["open", "save"]);
    expect(await n.file()).toMatchObject({ unsent: true });
  });

  it("takes the source's text into the file when it answers after the note was left", async () => {
    const link = fakeLink({ text: T("Plan", "one") });
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one\nmine"));
    link.answer = async (mine) => ({ text: { ...mine, body: "zero\none\nmine" } });
    await n.session.leave();
    await settle();
    expect(await n.file()).toMatchObject({ text: T("Plan", "zero\none\nmine"), unsent: false });
  });

  it("never shows an empty page for a note that didn't load", async () => {
    const link = fakeLink();
    link.open = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    expect(n.session.state).toMatchObject({ loaded: false, status: "failed" });
    n.type(T("typed into nothing"));
    await n.pause();
    expect(await n.file()).toBeUndefined();
    expect(link.calls).toEqual([]);
  });

  it("fills by itself after a read that failed, also when nothing else noticed the source was away", async () => {
    const link = fakeLink({ text: T("Plan", "one") });
    const read = link.open;
    link.open = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    await n.pause(retryDelay(0));
    expect(n.session.state.loaded).toBe(false);
    link.open = read;
    await n.pause(retryDelay(1));
    expect(n.session.state).toMatchObject({ loaded: true, text: T("Plan", "one"), status: "saved", error: undefined });
    expect(n.timers).toEqual([]);
  });

  it("sends what waits by itself after a save that failed, also when the note was opened again", async () => {
    const record: NoteRecord = { key: "n1", text: T("Kept", "text"), updatedAt: 5, unsent: true, state: { newId: "new1" } };
    const link = fakeLink();
    link.answer = async () => {
      throw new Away("no network");
    };
    const n = open({ link, record, resumed: true });
    await n.session.start();
    expect(n.session.state.status).toBe("onPhone");
    link.answer = undefined;
    await n.pause(retryDelay(0));
    expect(link.saved).toEqual([T("Kept", "text")]);
    expect(n.session.state.status).toBe("saved");
    expect(await n.file()).toMatchObject({ unsent: false });
  });

  it("tries nothing more by itself once the note was left", async () => {
    const link = fakeLink();
    link.answer = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Offline"));
    await n.pause();
    await n.session.leave();
    await settle();
    expect(n.timers).toEqual([]);
  });

  it("opens from the phone's file when the source can't be reached", async () => {
    const record: NoteRecord = { key: "n1", text: T("Kept", "text"), updatedAt: 5, artifactId: "art1" };
    const link = fakeLink();
    link.open = async () => {
      throw new Away("no network");
    };
    const n = open({ link, record });
    await n.session.start();
    expect(n.session.state).toMatchObject({ loaded: true, text: T("Kept", "text"), status: "onPhone" });
  });

  it("writes and sends nothing for a new note nobody wrote in", async () => {
    const link = fakeLink();
    const n = open({ link });
    await n.session.start();
    await n.session.leave();
    await settle();
    expect(link.calls).toEqual(["open"]);
    expect(await n.file()).toBeUndefined();
  });

  it("makes typing wait while an earlier draft needs a choice, then goes on with the text chosen", async () => {
    const old = { text: T("Plan", "my old draft"), updatedAt: 99 };
    const link = fakeLink({ text: T("Plan", "version 3"), old });
    const n = open({ link });
    await n.session.start();
    n.editor.text = T("Plan", "version 3");
    expect(n.session.state.old).toEqual(old);
    n.session.typed(T("Plan", "typed anyway"));
    expect(n.session.state.text).toEqual(T("Plan", "version 3"));
    await n.session.useOld();
    expect(n.session.state.old).toBeUndefined();
    expect(n.editor.text).toEqual(T("Plan", "my old draft"));
  });

  it("says so when the phone can't write the file", async () => {
    const link = fakeLink();
    const n = open({ link });
    await n.session.start();
    diskOf(n.store).write = async () => {
      throw new Error("No room left on the phone.");
    };
    n.type(T("No room"));
    await expect(n.session.flush()).rejects.toThrow("No room");
    expect(n.session.state).toMatchObject({ status: "failed", error: "No room left on the phone." });
  });
});

describe("a note on a source, with things happening at once", () => {
  /** A note open with its first text on the source. */
  async function opened(text = T("Plan", "one")) {
    const link = fakeLink({ text });
    const n = open({ link });
    await n.session.start();
    n.editor.text = text;
    return { ...n, link };
  }

  it("never counts what was typed as sent because something changed elsewhere", async () => {
    const n = await opened();
    n.type(T("Plan", "one, two"));
    n.session.changed();
    await settle();
    expect(n.link.calls).toEqual(["open"]);
    await n.pause();
    expect(n.link.saved).toEqual([T("Plan", "one, two")]);
    expect(await n.file()).toMatchObject({ unsent: false });
  });

  it("sends what waits when it hears of a change with the pause long over", async () => {
    const n = await opened();
    n.link.answer = async () => {
      throw new Away();
    };
    n.type(T("Plan", "offline"));
    await n.pause();
    n.link.answer = undefined;
    n.session.changed();
    await settle();
    expect(n.link.calls).toEqual(["open", "save", "save"]);
    expect(n.session.state.status).toBe("saved");
  });

  it("has on the phone what is typed while a save is on its way, with that save's text beside it", async () => {
    const n = await opened();
    const answer = gate();
    n.link.answer = async (mine) => {
      await answer.wait;
      return { text: mine };
    };
    n.type(T("Plan", "first"));
    await n.pause();
    n.type(T("Plan", "second"));
    await n.pause();
    expect(await n.file()).toMatchObject({ text: T("Plan", "second"), unsent: true });
    answer.open();
    await settle();
    expect(n.link.saved).toEqual([T("Plan", "first"), T("Plan", "second")]);
    expect(await n.file()).toMatchObject({ text: T("Plan", "second"), unsent: false });
  });

  it("writes nothing any more for a person who signed out while a save was on its way", async () => {
    const n = await opened();
    const answer = gate();
    n.link.answer = async (mine) => {
      await answer.wait;
      return { text: mine };
    };
    n.type(T("Plan", "first account"));
    await n.session.leave();
    await n.store.clear();
    answer.open();
    await settle();
    expect(await n.file()).toBeUndefined();
    expect(n.link.calls).toEqual(["open", "save"]);
  });

  it("leaves the file to the page that opened the note again, whenever an answer to the first one comes", async () => {
    const n = await opened();
    const answer = gate();
    n.link.answer = async (mine) => {
      await answer.wait;
      return { text: mine };
    };
    n.type(T("Plan", "first"));
    await n.session.leave();
    const link = fakeLink();
    link.answer = async () => {
      throw new Away();
    };
    const again = open({ link, record: await n.file(), store: n.store, resumed: true });
    const started = again.session.start();
    again.type(T("Plan", "second"));
    await again.pause();
    answer.open();
    await started;
    await settle();
    expect(await n.file()).toMatchObject({ text: T("Plan", "second"), unsent: true });
  });

  it("keeps what is typed when an older app's draft appears, and sends it after Discard", async () => {
    const n = await opened();
    const old = { text: T("Plan", "private"), updatedAt: 7 };
    n.link.answer = async (mine) => {
      n.link.old = old;
      throw new Waits(mine);
    };
    n.type(T("Plan", "typed"));
    await n.pause();
    expect(n.session.state).toMatchObject({ old, text: T("Plan", "typed"), status: "onPhone" });
    expect(n.editor.text).toEqual(T("Plan", "typed"));
    expect(await n.file()).toMatchObject({ text: T("Plan", "typed"), unsent: true });
    n.link.answer = undefined;
    n.link.old = undefined;
    await n.session.discardOld();
    expect(n.link.saved).toEqual([T("Plan", "typed")]);
    expect(n.session.state).toMatchObject({ old: undefined, status: "saved" });
  });

  it("keeps a line written elsewhere while Discard was pressed: it comes into the editor before anything is saved", async () => {
    const n = await opened();
    n.link.answer = async (mine) => {
      n.link.old = { text: T("Plan", "private"), updatedAt: 7 };
      throw new Waits(mine);
    };
    n.type(T("Plan", "typed"));
    await n.pause();
    n.link.answer = undefined;
    n.link.old = undefined;
    n.link.discarded = async () => T("Plan", "typed\nfrom the agent");
    await n.session.discardOld();
    expect(n.editor.text).toEqual(T("Plan", "typed\nfrom the agent"));
    expect(n.link.saved).toEqual([T("Plan", "typed\nfrom the agent")]);
  });

  it("shows what was written elsewhere when a choice is refused, and leaves the choice open", async () => {
    const n = await opened();
    const old = { text: T("Plan", "private"), updatedAt: 7 };
    n.link.answer = async (mine) => {
      n.link.old = old;
      throw new Waits(mine);
    };
    n.type(T("Plan", "typed"));
    await n.pause();
    n.link.discarded = async () => {
      throw new Waits(T("Plan", "typed\nfrom the agent"));
    };
    await n.session.discardOld();
    expect(n.editor.text).toEqual(T("Plan", "typed\nfrom the agent"));
    expect(n.session.state.old).toEqual(old);
    expect(n.link.saved).toEqual([]);
  });

  it("gives what is typed to the older draft the person goes on with", async () => {
    const n = await opened();
    n.link.answer = async (mine) => {
      n.link.old = { text: T("Plan", "private"), updatedAt: 7 };
      throw new Waits(mine);
    };
    n.type(T("Plan", "typed"));
    await n.pause();
    await n.session.useOld();
    expect(n.link.usedWith).toEqual(T("Plan", "typed"));
  });

  it("knows the note, and its events, once it was kept", async () => {
    const link = fakeLink();
    link.save = async (mine) => {
      link.calls.push("save");
      link.snapshot = () => ({ newId: "new1", revision: 1, draftId: "d1" });
      return { text: mine };
    };
    link.keep = async () => {
      link.artifactId = "t9";
      link.version = 1;
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("New"));
    await n.pause();
    await n.session.keep();
    await settle();
    expect(n.session.state).toMatchObject({ artifactId: "t9", version: 1 });
    expect(n.session.isAbout({ ref: "p1", thread: "t9" })).toBe(true);
  });

  it("says so when the note was deleted elsewhere, and what is typed then becomes a new note", async () => {
    const n = await opened();
    n.type(T("Plan", "mine"));
    await n.pause();
    n.link.answer = async () => {
      throw new Gone();
    };
    n.session.changed();
    await settle();
    expect(n.session.state.error).toContain("deleted somewhere else");
    expect(await n.file()).toBeUndefined();
    n.link.answer = undefined;
    n.type(T("Plan", "still needed"));
    await n.pause();
    expect(n.link.saved.at(-1)).toEqual(T("Plan", "still needed"));
    expect(await n.file()).toMatchObject({ text: T("Plan", "still needed"), unsent: false });
  });

  it("leaves no error unheard when the pause ends and the phone is full", async () => {
    const n = await opened();
    const unheard: unknown[] = [];
    const hear = (e: unknown) => void unheard.push(e);
    process.on("unhandledRejection", hear);
    diskOf(n.store).write = async () => {
      throw new Error("No room left on the phone.");
    };
    n.type(T("Plan", "too much"));
    await n.pause();
    await settle();
    process.off("unhandledRejection", hear);
    expect(unheard).toEqual([]);
  });
});

describe("a note on this phone only", () => {
  it("is written to the phone and goes nowhere else", async () => {
    const n = open();
    await n.session.start();
    expect(n.session.state).toMatchObject({ loaded: true, status: "onPhone" });
    n.type(T("Private", "thought"));
    expect(n.session.state.status).toBe("saving");
    await n.pause();
    expect(n.session.state.status).toBe("onPhone");
    const file = await n.file();
    expect(file).toMatchObject({ text: T("Private", "thought") });
    expect(file?.unsent).toBeUndefined();
    expect(file?.state).toBeUndefined();
  });

  it("takes no part in what happens on a source", async () => {
    const n = open();
    await n.session.start();
    n.type(T("Mine", "words"));
    await n.pause();
    expect(n.session.isAbout({ ref: "d1", thread: "t9" })).toBe(false);
    n.session.changed();
    await settle();
    expect(n.session.state).toMatchObject({ text: T("Mine", "words"), status: "onPhone" });
    expect((await n.file())?.state).toBeUndefined();
  });

  it("keeps a version to go back to on leaving and after five minutes without a change", async () => {
    const n = open();
    await n.session.start();
    n.type(T("Private", "one"));
    await n.pause();
    await n.pause(NOTE_IDLE_MS);
    expect((await n.file())?.versions?.map((v) => v.text.body)).toEqual(["one"]);
    n.type(T("Private", "two"));
    await n.session.leave();
    expect((await n.file())?.versions?.map((v) => v.text.body)).toEqual(["one", "two"]);
  });

  it("writes nothing more once the note was moved away, also not on leaving", async () => {
    const n = open();
    await n.session.start();
    n.type(T("Private", "one"));
    await n.session.flush();
    await n.store.remove("n1");
    n.session.gone();
    await n.session.leave();
    expect(await n.file()).toBeUndefined();
  });

  it("puts an earlier text back and keeps the one it replaces", async () => {
    const record: NoteRecord = { key: "n1", text: T("Private", "two"), updatedAt: 5, versions: [{ at: 1, text: T("Private", "one") }] };
    const n = open({ record });
    await n.session.start();
    await n.session.putBack(T("Private", "one"));
    expect(n.editor.text).toEqual(T("Private", "one"));
    const file = await n.file();
    expect(file?.text).toEqual(T("Private", "one"));
    expect(file?.versions?.map((v) => v.text.body)).toEqual(["one", "two", "one"]);
  });

  it("writes the file again on a retry, once there is room", async () => {
    const n = open();
    await n.session.start();
    const write = n.disk.write;
    n.disk.write = async () => {
      throw new Error("full");
    };
    n.type(T("mine"));
    await n.pause();
    expect(n.session.state.status).toBe("failed");
    n.disk.write = write;
    n.session.retry();
    await settle();
    expect((await n.file())?.text.title).toBe("mine");
    expect(n.session.state.status).toBe("onPhone");
  });

  it("keeps the words typed a moment ago when an earlier text is put back", async () => {
    const n = open();
    await n.session.start();
    n.type(T("first"));
    await n.pause();
    await n.pause(NOTE_IDLE_MS);
    n.type(T("second"));
    await n.session.putBack(T("first"));
    expect((await n.file())?.versions?.map((v) => v.text.title)).toEqual(["first", "second", "first"]);
  });
});

describe("typing while another device's line comes in", () => {
  /** The other device's text is on its way, and its answer waits. */
  async function comingIn() {
    const link = fakeLink({ text: T("Plan", "one") });
    const n = open({ link });
    await n.session.start();
    n.editor.text = T("Plan", "one");
    const answer = gate();
    link.answer = async () => {
      await answer.wait;
      link.answer = undefined;
      return { text: T("Plan", "other"), unkept: true };
    };
    return { link, n, answer };
  }

  it("has what was typed on the phone when the person leaves before the answer, and after it", async () => {
    const { n, answer } = await comingIn();
    n.session.changed();
    await settle();
    n.type(T("Plan", "mine"));
    await n.session.leave();
    expect(await n.file()).toMatchObject({ text: { body: "mine" }, unsent: true });
    answer.open();
    await settle();
    expect((await n.file())?.text.body).toContain("mine");
  });

  it("saves the line too when the editor couldn't take it", async () => {
    const { link, n, answer } = await comingIn();
    n.session.changed();
    await settle();
    n.editor.refuse = 1;
    answer.open();
    await settle();
    n.type(T("Plan", `${n.editor.text.body} more`));
    await n.pause();
    expect(link.saved.at(-1)?.body).toContain("other");
  });

  it("shows it when what was typed is taken back before the pause is over", async () => {
    const { n, answer } = await comingIn();
    n.type(T("Plan", "temporary"));
    n.session.changed();
    await settle();
    n.type(T("Plan", "one"));
    answer.open();
    await n.pause();
    expect(n.editor.text.body).toBe("other");
  });
});

it("reads a note once: words typed while a second read waited for its turn stay", async () => {
  const link = fakeLink({ text: T("Plan", "one") });
  const read = gate();
  const first = link.open.bind(link);
  link.open = async (mine) => {
    await read.wait;
    return first(mine);
  };
  const n = open({ link });
  const started = n.session.start();
  await settle();
  // The connection is back while the note is still loading.
  n.session.retry();
  read.open();
  await started;
  n.type(T("Plan", "one and mine"));
  await settle();
  expect(n.editor.text.body).toBe("one and mine");
  await n.pause();
  expect(link.saved.at(-1)?.body).toBe("one and mine");
});

it("a page that was left and hears of a deletion leaves the file to the page that is open now", async () => {
  const link = fakeLink({ text: T("Plan", "one") });
  const a = open({ link });
  await a.session.start();
  const answer = gate();
  link.answer = async () => {
    await answer.wait;
    throw new Gone();
  };
  a.session.changed();
  await settle();
  await a.session.leave();
  const next = gate();
  const newer = fakeLink();
  newer.answer = async () => {
    await next.wait;
    throw new Away();
  };
  const b = open({ store: a.store, link: newer, record: await a.file(), resumed: true });
  void b.session.start();
  b.type(T("Plan", "pending"));
  await b.session.flush();
  expect(await b.file()).toMatchObject({ unsent: true, text: { body: "pending" } });
  answer.open();
  await settle();
  expect((await b.file())?.text.body).toBe("pending");
});
