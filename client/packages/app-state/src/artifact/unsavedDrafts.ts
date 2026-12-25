// Canvas text that could not be saved: kept in memory and, with a shelf, on the device, so that opening the canvas again
// shows it, also after the app closed. It belongs to the person who typed it in the source it was typed for, and
// nobody else gets it: whoever fills the shelf empties it when that person signs out or someone else signs in.
import type { Client } from "@cadenza/app-transport";
import { DraftHold } from "./drafts.ts";
import type { HoldState } from "./draftTexts.ts";
import type { DraftText } from "./draftTexts.ts";

interface UnsavedDraft {
  content: DraftText;
  error: unknown;
  /** The editor's hold on its draft: what it last saw of it, so a retry can't replace a newer save unseen. */
  hold: DraftHold;
}

/** One taken out for an editor: its place, and the save on its way if there is one, to wait for before the next. */
interface TakenDraft extends UnsavedDraft {
  slot: string;
  saving?: Promise<unknown>;
}

/** One person at one source; someone else there is another object. */
interface DraftOwner {
  readonly source: string;
}

/** Where the device keeps texts, by source and slot (one per editor). Nothing here throws. */
export interface DraftShelf {
  all(source: string): [slot: string, text: string][];
  /** False when the device has no room or storage. */
  put(source: string, slot: string, text: string): boolean;
  remove(source: string, slot: string): void;
  /** Whether another page has this text open right now. */
  busy?(source: string, slot: string): boolean;
}

/** One text as the shelf holds it. */
interface Shelved {
  v: 1;
  key: string;
  at: number;
  content: DraftText;
  hold: HoldState;
}

interface Kept {
  /** What the shelf held of it, to notice when another page wrote a newer one. */
  text?: string;
  owner: DraftOwner;
  slot: string;
  key: string;
  draft: UnsavedDraft;
  at: number;
  shelved: boolean;
  /** Typed since this page or app started. */
  fresh: boolean;
  saving?: Promise<unknown>;
}

/** What an editor opens. The canvas comes first: its draft may be another one when the editor opens again. */
export function draftKey(draftId: string | undefined, artifactId: string | undefined): string {
  return artifactId ? `a:${artifactId}` : draftId ? `d:${draftId}` : "new";
}

const isBlank = ({ title, body, files }: DraftText) => !title.trim() && !body.trim() && !files.length;

const newSlot = () => `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;

function parse(text: string): Shelved | undefined {
  try {
    const s = JSON.parse(text) as Partial<Shelved>;
    const c = s.content;
    const whole = s.v === 1 && typeof s.key === "string" && typeof s.hold?.newId === "string";
    if (whole && typeof c?.title === "string" && typeof c.body === "string" && Array.isArray(c.files)) return s as Shelved;
  } catch {
    // Cut short or written by another version: left alone.
  }
  return undefined;
}

export class UnsavedDrafts {
  private readonly owners = new Map<string, DraftOwner>();
  private kept: Kept[] = [];
  /** The places of editors on the screen: their texts are theirs. */
  private readonly open = new Set<string>();
  private readonly listeners = new Set<() => void>();

  /** random is for a device without Web Crypto. */
  constructor(
    private readonly shelf?: DraftShelf,
    private readonly random?: (bytes: number) => Uint8Array,
  ) {}

  /** How many texts typed since the start wait here, their editors closed. */
  get size(): number {
    return this.kept.filter((k) => k.fresh).length;
  }

  /** Who is typing in a source now; an editor asks once, when it opens. */
  owner(source: string): DraftOwner {
    const owner = this.owners.get(source) ?? { source };
    this.owners.set(source, owner);
    return owner;
  }

  /** False once someone else took the owner's place. */
  isHere(owner: DraftOwner): boolean {
    return this.owners.get(owner.source) === owner;
  }

  /** A place for a new editor's text. */
  slot(): string {
    return newSlot();
  }

  /** Puts the text of an editor that is still open on the device too, in case the app closes. */
  shelve(owner: DraftOwner, slot: string, key: string, draft: Pick<UnsavedDraft, "content" | "hold">): boolean {
    if (!this.isHere(owner)) return false;
    this.open.add(slot);
    return this.write(owner, slot, key, draft);
  }

  /** Keeps a draft for its owner, its editor closed; false when someone else is there now. */
  keep(owner: DraftOwner, key: string, draft: UnsavedDraft, slot = newSlot()): boolean {
    this.open.delete(slot);
    if (!this.isHere(owner)) return false;
    const shelved = this.write(owner, slot, key, draft);
    this.kept.push({ owner, slot, key, draft, at: Date.now(), shelved, text: this.onShelf(owner, slot), fresh: true });
    for (const f of this.listeners) f();
    return true;
  }

  /** Whether the device has this text, so that it outlasts the app. */
  isShelved(owner: DraftOwner, slot: string): boolean {
    return this.onShelf(owner, slot) !== undefined;
  }

  private onShelf(owner: DraftOwner, slot: string): string | undefined {
    return this.shelf?.all(owner.source).find(([s]) => s === slot)?.[1];
  }

  /** Calls f with each text kept as its editor closes. Returns the unsubscribe. */
  onKept(f: () => void): () => void {
    this.listeners.add(f);
    return () => void this.listeners.delete(f);
  }

  /**
   * Gives the newest kept draft to an editor, to show it again; an older one of the same canvas comes next time. It stays
   * on the device until done.
   */
  take(owner: DraftOwner, key: string, client: Client): TakenDraft | undefined {
    if (!this.isHere(owner)) return undefined;
    const found = this.waiting(owner, client)
      .filter((k) => k.key === key)
      .at(-1);
    if (!found) return undefined;
    this.kept = this.kept.filter((k) => k !== found);
    this.open.add(found.slot);
    return { ...found.draft, slot: found.slot, saving: found.saving };
  }

  /** The text is saved or discarded. */
  done(owner: DraftOwner, slot: string): void {
    this.open.delete(slot);
    if (!this.isHere(owner)) return;
    this.kept = this.kept.filter((k) => k.slot !== slot);
    this.shelf?.remove(owner.source, slot);
  }

  /** What waits for this person here, oldest first: their editors are closed, or closed with the app. */
  waiting(owner: DraftOwner, client: Client): Kept[] {
    if (!this.isHere(owner)) return [];
    const all = this.shelf?.all(owner.source) ?? [];
    const slots = new Set(all.map(([slot]) => slot));
    // One that was on the device and is not any more was saved or taken by another tab.
    this.kept = this.kept.filter((k) => k.owner !== owner || !k.shelved || slots.has(k.slot));
    for (const [slot, text] of all) {
      const had = this.kept.find((k) => k.slot === slot);
      // Changed since, it was typed in another page. One the device had no room for is newer than what is there.
      if (this.open.has(slot) || (had && (!had.shelved || had.text === text))) continue;
      const s = parse(text);
      if (!s) continue;
      const draft = { content: s.content, error: undefined, hold: DraftHold.from(client, s.hold, this.random) };
      this.kept = this.kept.filter((k) => k !== had);
      this.kept.push({ owner, slot, key: s.key, draft, at: s.at, shelved: true, text, fresh: false, saving: had?.saving });
    }
    return this.kept.filter((k) => k.owner === owner && !this.shelf?.busy?.(owner.source, k.slot)).sort((a, b) => a.at - b.at);
  }

  /** The sources with text this page or app holds, also what the device had no room for. */
  sources(): string[] {
    return [...new Set(this.kept.map((k) => k.owner.source))];
  }

  /**
   * How many canvases of a source have text that is not saved, open or closed. Two texts of one canvas count once, and
   * a new one that was emptied again doesn't.
   */
  count(source: string): number {
    const keys = new Map<string, string>();
    const add = (slot: string, key: string, content: DraftText) => {
      if (key !== "new" || !isBlank(content)) keys.set(slot, key);
    };
    for (const [slot, text] of this.shelf?.all(source) ?? []) {
      const s = parse(text);
      if (s) add(slot, s.key, s.content);
    }
    for (const k of this.kept) if (k.owner.source === source && !k.shelved) add(k.slot, k.key, k.draft.content);
    return new Set([...keys].map(([slot, key]) => (key === "new" ? slot : key))).size;
  }

  /** The person left the source, or without one, every source. */
  forget(source?: string): void {
    if (source === undefined) this.owners.clear();
    else this.owners.delete(source);
    this.kept = this.kept.filter((k) => this.isHere(k.owner));
  }

  private write(owner: DraftOwner, slot: string, key: string, { content, hold }: Pick<UnsavedDraft, "content" | "hold">): boolean {
    const text = (brief: boolean) => JSON.stringify({ v: 1, key, at: Date.now(), content, hold: hold.state(brief) } satisfies Shelved);
    const { shelf } = this;
    return !!shelf && (shelf.put(owner.source, slot, text(false)) || shelf.put(owner.source, slot, text(true)));
  }
}
