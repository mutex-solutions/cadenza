// The notes this phone keeps as files: one file per note, per place. A note is written here before it is sent, so
// what was typed without a connection, or just before the app was closed, is still there. A note that lives on this
// phone only is kept nowhere else. No call here reaches a server.
import { PlainError } from "@cadenza/app-transport";
import type { DraftText } from "@cadenza/app-state";

/** The place of notes that live on this phone only. A source's notes are kept under the source's id. */
export const PHONE = "phone";

/** One place's folder of note files. Any call may reject. */
export interface NoteDisk {
  read(name: string): Promise<string | undefined>;
  /** Replaces the file in one step: a write cut short leaves the file as it was. */
  write(name: string, text: string): Promise<void>;
  remove(name: string): Promise<void>;
  list(): Promise<{ name: string }[]>;
  clear(): Promise<void>;
}

/** A text of a phone-only note kept to go back to. */
export interface LocalVersion {
  at: number;
  text: DraftText;
}

export interface NoteRecord {
  /** The note's name on this phone: it never changes, also when the server gives the note an id. */
  key: string;
  text: DraftText;
  /** When the text last changed here, in milliseconds. */
  updatedAt: number;
  /** The server has not confirmed this text. Never set on a note of this phone only. */
  unsent?: boolean;
  /** How to go on saving after a restart: the editor's hold on the note, as it gives it. */
  state?: unknown;
  /** The server's ids, once known: how a row of the library finds its file. */
  artifactId?: string;
  draftId?: string;
  /** A move to a source that began: what its next try goes on from. */
  moving?: unknown;
  /** Its owner no longer shares it: the words not sent stay here, to copy. */
  closed?: boolean | "view";
  /** Earlier texts of a phone-only note, newest last. */
  versions?: LocalVersion[];
  /** In the file only: the id of the sign-in it was written under. */
  by?: string;
}

const NAME = /^[A-Za-z0-9_-]{1,80}$/;
const fileOf = (key: string) => `${key}.json`;

function readRecord(text: string | undefined): NoteRecord | undefined {
  if (text === undefined) return undefined;
  try {
    const r = JSON.parse(text) as Partial<NoteRecord> | null;
    if (!r || typeof r.key !== "string" || !NAME.test(r.key) || typeof r.text !== "object" || r.text === null) return undefined;
    const t = r.text as Partial<DraftText>;
    if (typeof t.title !== "string" || typeof t.body !== "string" || !Array.isArray(t.files)) return undefined;
    return { ...(r as NoteRecord), updatedAt: typeof r.updatedAt === "number" ? r.updatedAt : 0 };
  } catch {
    return undefined;
  }
}

const CANT_READ = "The phone can't read this note right now. Try again in a moment.";

/** One page's right to a note's file. It ends when the note is opened again, or when the place is emptied. */
export type Claim = { readonly key: string };

/** One place's notes. Reads come from memory after the first; writes of one note go to its file one after another. */
export class NoteStore {
  private all: Promise<Map<string, NoteRecord>> | undefined;
  private writes = new Map<string, Promise<void>>();
  /** Notes whose last write failed: the file is older than what memory has. */
  private failed = new Set<string>();
  /** Those of them the phone refused: only memory has their newest words. A write on its way is not one. */
  private refused = new Set<string>();
  private claims = new Map<string, Claim>();
  private requests = new Map<string, Promise<void>>();
  private listeners = new Set<() => void>();
  /** Counts the times the place was emptied: a write that began before is not finished after. */
  private cleared = 0;
  /** The emptying under way, or the last one: what is written after it began is not deleted by it. */
  private clearing: Promise<void> = Promise.resolve();
  /** Some file is there and could not be read. */
  private unread = false;
  /** Notes whose file names a sign-in while nobody can say which one there is now: not used and not written over. */
  private withheld = new Set<string>();

  /** signIn: the id of the sign-in the place has now; nothing when that isn't known, or nobody signs in there. */
  constructor(
    private readonly disk: NoteDisk,
    private readonly signIn?: () => Promise<string | null | undefined>,
  ) {}

  private async load(): Promise<Map<string, NoteRecord>> {
    const at = this.cleared;
    this.all ??= (async () => {
      const out = new Map<string, NoteRecord>();
      await this.readInto(out);
      return out;
    })();
    const all = await this.all;
    if (!this.withheld.size || at !== this.cleared) return all;
    // The sign-in's id could not be read: it is tried again each time the notes are asked for.
    const had = all.size;
    await this.readInto(all);
    if (all.size !== had) this.changed();
    return all;
  }

  /** Reads the files `out` doesn't have. */
  private async readInto(out: Map<string, NoteRecord>): Promise<void> {
    const at = this.cleared;
    let unread = false;
    const withheld = new Set<string>();
    const names = await this.disk.list().catch(() => ((unread = true), []));
    const signIn = this.signIn && (await this.signIn().catch(() => undefined));
    for (const { name } of names) {
      const key = name.replace(/\.json$/, "");
      if (key === name || out.has(key)) continue;
      // A file that can't be read is left alone: it may be read by a later version of the app.
      const r = readRecord(await this.disk.read(name).catch(() => undefined));
      // One written or removed meanwhile is as it was left.
      if (out.has(key) || this.writes.has(key)) continue;
      // Another person's, or from before a sign-out: never shown or sent. Signing out deletes it, reading nothing.
      if (r?.by && signIn && r.by !== signIn) continue;
      if (r?.by && !signIn) withheld.add(key);
      else if (r && r.key === key) out.set(key, r);
      else unread = true;
    }
    if (at !== this.cleared) return;
    this.unread = unread || withheld.size > 0;
    this.withheld = withheld;
  }

  /** Whether every note of the place is known; files that could not be read before are tried again. */
  async readable(): Promise<boolean> {
    const all = await this.load();
    const had = all.size;
    if (this.unread) await this.readInto(all);
    if (all.size !== had) this.changed();
    return !this.unread;
  }

  /** Every note of the place, the one changed last first. */
  async list(): Promise<NoteRecord[]> {
    return [...(await this.load()).values()].sort((a, b) => b.updatedAt - a.updatedAt);
  }

  async get(key: string): Promise<NoteRecord | undefined> {
    return (await this.load()).get(key);
  }

  /** The file of a note of the server, by one of its ids. */
  async find(ids: { artifactId?: string; draftId?: string }): Promise<NoteRecord | undefined> {
    const all = [...(await this.load()).values()];
    return (
      (ids.artifactId ? all.find((r) => r.artifactId === ids.artifactId) : undefined) ??
      (ids.draftId ? all.find((r) => r.draftId === ids.draftId) : undefined)
    );
  }

  /** Writes the note. It resolves once the file is on the phone. */
  async put(record: NoteRecord): Promise<void> {
    const at = this.cleared;
    const all = await this.load();
    if (at === this.cleared) await this.keep(all, record);
  }

  /** What compares a file first calls this and `drop` with nothing waited for between: another write could come there. */
  private async keep(all: Map<string, NoteRecord>, record: NoteRecord): Promise<void> {
    if (!NAME.test(record.key)) throw new Error("not a note's name");
    if (this.withheld.has(record.key)) throw new PlainError(CANT_READ);
    const at = this.cleared;
    all.set(record.key, record);
    this.changed();
    await this.toDisk(record.key, async () => {
      const by = this.signIn && (await this.signIn().catch(() => undefined));
      if (at !== this.cleared) return;
      this.failed.add(record.key);
      try {
        await this.disk.write(fileOf(record.key), JSON.stringify(by ? { ...record, by } : record));
      } catch (e) {
        if (at === this.cleared) this.refused.add(record.key);
        this.changed();
        throw e;
      }
      this.failed.delete(record.key);
      if (this.refused.delete(record.key)) this.changed();
    });
  }

  /** Whether the phone refused the note's newest words: they are gone when the app closes. */
  unwritten(key: string): boolean {
    return this.refused.has(key);
  }

  /** Takes over the note's file: whoever had it before writes nothing more, whatever still comes back to them. */
  claim(key: string): Claim {
    const claim = { key };
    this.claims.set(key, claim);
    return claim;
  }

  /** Tells later whether the place still has the person it has now: it is emptied when they leave. */
  samePerson(): () => boolean {
    const at = this.cleared;
    return () => at === this.cleared;
  }

  holds(claim: Claim): boolean {
    return this.claims.get(claim.key) === claim;
  }

  /**
   * Writes the note as `next` makes it from what is kept now; nothing when `next` gives that back and the file has
   * it. False, and nothing is written, when the claim is over.
   */
  async write(claim: Claim, next: (kept: NoteRecord | undefined) => NoteRecord | undefined): Promise<boolean> {
    const all = await this.load();
    if (!this.holds(claim)) return false;
    const kept = all.get(claim.key);
    const record = next(kept);
    if (record && (record !== kept || this.failed.has(claim.key))) await this.keep(all, record);
    return true;
  }

  /** Writes the note only while its file is still `kept`. False when somebody changed or removed it since. */
  async replace(kept: NoteRecord, next: NoteRecord): Promise<boolean> {
    const at = this.cleared;
    const all = await this.load();
    if (at !== this.cleared || all.get(kept.key) !== kept) return false;
    await this.keep(all, next);
    return true;
  }

  /** Removes the note only while its file is still `kept`. False when somebody changed it since. */
  async removeKept(kept: NoteRecord): Promise<boolean> {
    const at = this.cleared;
    const all = await this.load();
    if (at !== this.cleared || all.get(kept.key) !== kept) return false;
    await this.drop(all, kept.key);
    return true;
  }

  /** Removes the note's file, unless the claim is over: it is another page's by then. */
  async removeClaimed(claim: Claim): Promise<void> {
    const all = await this.load();
    if (this.holds(claim)) await this.drop(all, claim.key);
  }

  /** Runs what talks to the source about one note after what talked about it before: two at once would answer each other. */
  request(key: string, f: () => Promise<void>): Promise<void> {
    const next = (this.requests.get(key) ?? Promise.resolve()).catch(() => undefined).then(f);
    this.requests.set(key, next);
    const done = () => this.requests.get(key) === next && this.requests.delete(key);
    next.then(done, done);
    return next;
  }

  /** Whether something talks to a source about the note now, or waits for its turn. */
  busy(key: string): boolean {
    return this.requests.has(key);
  }

  async remove(key: string): Promise<void> {
    await this.drop(await this.load(), key);
  }

  private async drop(all: Map<string, NoteRecord>, key: string): Promise<void> {
    if (this.withheld.has(key)) throw new PlainError(CANT_READ);
    this.refused.delete(key);
    if (all.delete(key)) this.changed();
    await this.toDisk(key, () => this.disk.remove(fileOf(key)));
  }

  /** Deletes every note of the place: the person left the source. Rejects when the phone still has them. */
  async clear(): Promise<void> {
    const at = ++this.cleared;
    this.claims.clear();
    this.failed.clear();
    this.refused.clear();
    this.all = Promise.resolve(new Map());
    this.unread = false;
    this.withheld = new Set();
    this.changed();
    // A write on its way would put its file back after the folder was emptied.
    const before = [this.clearing, ...[...this.writes.values()].map((w) => w.catch(() => undefined))];
    this.writes = new Map();
    const done = Promise.all(before).then(() => this.disk.clear());
    this.clearing = done.catch(() => undefined);
    try {
      await done;
    } catch (e) {
      // They are still there: read again, not taken for gone.
      if (at === this.cleared) this.unread = true;
      throw e;
    }
  }

  subscribe(f: () => void): () => void {
    this.listeners.add(f);
    return () => void this.listeners.delete(f);
  }

  private toDisk(key: string, f: () => Promise<void>): Promise<void> {
    const next = (this.writes.get(key) ?? this.clearing).catch(() => undefined).then(f);
    this.writes.set(key, next);
    return next;
  }

  private changed(): void {
    for (const f of this.listeners) f();
  }
}

/** Every place's notes on this phone. */
export class Notes {
  private stores = new Map<string, NoteStore>();

  constructor(
    private readonly diskOf: (place: string) => NoteDisk,
    private readonly signInOf?: (sourceId: string) => Promise<string | null | undefined>,
  ) {}

  of(place: string): NoteStore {
    let s = this.stores.get(place);
    const { signInOf } = this;
    if (!s)
      this.stores.set(place, (s = new NoteStore(this.diskOf(place), place === PHONE ? undefined : signInOf && (() => signInOf(place)))));
    return s;
  }

  /** The person left a source, or somebody else signed in to it: its notes go. The phone's own notes never go this way. Rejects when the phone still has some. */
  async forget(sourceId: string): Promise<void> {
    if (sourceId === PHONE) return;
    await this.of(sourceId).clear();
  }
}

/** A name for a new note on this phone. */
export function newNoteKey(random: (n: number) => Uint8Array): string {
  return "n" + [...random(12)].map((b) => b.toString(16).padStart(2, "0")).join("");
}
