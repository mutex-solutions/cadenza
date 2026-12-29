// The source side of an open note, with a reply chosen by the test.
import { mergeNote, showAhead, type DraftText, type NoteSaved } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { memoryDisk } from "../../test/noteDisk";
import { NoteSession } from "./session";
import type { NoteLink, SessionDeps, SessionState } from "./sessionState";
import { NoteStore, type NoteRecord } from "./store";
import { NOTE_PAUSE_MS } from "./timing";

export const T = (title: string, body = ""): DraftText => ({ title, body, files: [] });
/** An older app's draft appeared; `text` is what was typed, with the latest version in it. */
export class Waits extends Error {
  constructor(readonly text?: DraftText) {
    super("waits");
  }
}
/** A stand-in for the note on its source: each save and read is answered by the test. */
export function fakeLink(start: { text?: DraftText; old?: { text: DraftText; updatedAt: number } } = {}) {
  const calls: string[] = [];
  let revision = 0;
  /** The text the source has. */
  let there = start.text;
  /** What was given and the editor may not have yet, as the hold keeps it. */
  let ahead: Parameters<typeof showAhead>[1] | undefined;
  const give = <T extends NoteSaved>(from: DraftText, out: T): T => {
    if (JSON.stringify(from) !== JSON.stringify(out.text))
      ahead = { other: { text: "Also changed elsewhere. Your text was kept.", version: link.version }, ...out, from };
    return out;
  };
  const link = {
    artifactId: undefined as string | undefined,
    owner: undefined as { handle: string; name: string } | undefined,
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

export class Away extends Error {}
export class Gone extends Error {}
export class Closed extends Error {}
/** A promise and what ends it. */
export function gate(): { wait: Promise<void>; open: () => void } {
  let open = () => {};
  const wait = new Promise<void>((r) => (open = r));
  return { wait, open };
}

export function open(o: { link?: ReturnType<typeof fakeLink>; record?: NoteRecord; store?: NoteStore; resumed?: boolean } = {}) {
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
    away: (e) => e instanceof Away || (e instanceof ApiError && e.rateLimited),
    waits: (e) => (e instanceof Waits ? e : undefined),
    deleted: (e) => e instanceof Gone,
    closed: (e) => e instanceof Closed,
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
    now += ms;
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
export function diskOf(store: NoteStore): ReturnType<typeof memoryDisk> {
  return disks.get(store) ?? (store as unknown as { disk: ReturnType<typeof memoryDisk> }).disk;
}

export const settle = async () => {
  for (let i = 0; i < 20; i++) await Promise.resolve();
  await new Promise((r) => setTimeout(r, 0));
};
