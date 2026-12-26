// One open note page's saving: what was typed goes to this browser's storage at once and to the server after a short
// pause, the server's other text comes into the editor around the caret, and leaving asks the server to keep a version.
// No React and no editor code in here: the page hands in how to read and change the editor.
import {
  isGone,
  isRefused,
  NoteHold,
  NoteWaits,
  sameText,
  type DraftText,
  type NoteHoldState,
  type NoteStrip,
  type OldDraft,
} from "@cadenza/app-state";
import { NoteFiles } from "@cadenza/app-state/web";
import type { Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import {
  dropUnsentNote,
  forgottenMark,
  keepUnsentNote,
  noteLeft,
  storedNote,
  unsentNote,
  unsentNotes,
  type UnsentNote,
} from "../../../app/keptNotes.ts";
import { claim, isNew, send, sendingEnded, tabLocks, untilForgotten, type KeptNote } from "./noteSending.ts";

/** @internal Exported for its tests. */
export const SAVE_AFTER_MS = 800;
const STORE_AFTER_MS = 250;
const RETRY_FIRST_MS = 5_000;
const RETRY_MOST_MS = 60_000;

class DeletedElsewhere extends Error {
  override message = "This canvas was deleted somewhere else. What you write here now becomes a new one.";
}

export interface NoteView {
  status: "saved" | "saving" | "failed";
  strip?: NoteStrip;
  old?: OldDraft;
  artifactId?: string;
  /** What is being written, once the server has it. */
  draftId?: string;
  version: number;
  files: FileRef[];
  /** Why the last save failed. */
  error?: unknown;
  /** It was deleted somewhere else, and nothing was written since. */
  deleted: boolean;
}

/** The editor as saving needs it: the title is its first line. */
export interface NotePaper {
  text(): { title: string; body: string };
  /** Brings in another text made from `from`; false when the person typed on meanwhile. */
  apply(next: { title: string; body: string }, from: { title: string; body: string }): Promise<boolean>;
  setReadOnly(on: boolean): void;
}

const noteKey = (state: NoteHoldState) => (state.artifactId ? `a:${state.artifactId}` : `d:${state.draftId ?? state.newId}`);

/** An id of this browser's own. Not randomUUID: a page over plain HTTP has none. */
function editorId(): string {
  return Array.from(globalThis.crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");
}

export interface NoteStart {
  hold: NoteHold;
  text: DraftText;
  /** The text is from this browser and the server may not have it. */
  unsent: boolean;
  editor: string;
  release: () => void;
  /** Whether the kept text was forgotten since (sign-out): then this editor neither stores nor sends. */
  mark: string;
  owner?: string;
  /** What this browser had stored for the editor. */
  stored?: string;
}

/** Goes on from an editor's kept text as it is now; the caller has claimed the editor. */
function goOn(client: Client, scope: string, editor: string, release: () => void, mark: string): NoteStart | undefined {
  const now = unsentNote<KeptNote>(scope, editor);
  if (!now) return undefined;
  const { kept, owner } = now.entry;
  const hold = NoteHold.from(untilForgotten(client, scope, mark), kept.state);
  return { hold, text: kept.text, unsent: true, editor, release, mark, owner, stored: now.stored };
}

/**
 * Where a note page starts: the newest text this browser kept for the note, else the server's. Older kept texts of
 * the same note are sent first, so they are merged in and not lost.
 */
export async function startNote(
  client: Client,
  scope: string,
  at: { artifactId?: string; draftId?: string; onlyYou?: boolean },
  makeId: () => string = editorId,
): Promise<NoteStart> {
  const mark = forgottenMark(scope);
  const key = at.artifactId ? `a:${at.artifactId}` : at.draftId ? `d:${at.draftId}` : undefined;
  if (key) {
    const mine: { editor: string; release: () => void }[] = [];
    for (const { editor, entry } of unsentNotes<KeptNote>(scope)) {
      if (entry.note !== key) continue;
      const release = await claim(editor);
      if (release) mine.push({ editor, release });
    }
    const newest = mine.pop();
    for (const older of mine) {
      await send(client, scope, older.editor).catch(() => undefined);
      older.release();
    }
    const again = newest && goOn(client, scope, newest.editor, newest.release, mark);
    if (again) return again;
    // Without locks an open page stores on meanwhile, each time under another name.
    const moved = newest && !tabLocks() && unsentNotes<KeptNote>(scope).findLast(({ entry }) => entry.note === key);
    const latest = moved && goOn(client, scope, moved.editor, newest.release, mark);
    if (latest) return latest;
    newest?.release();
  }
  if (!key) {
    const again = await refusedNewNote(client, scope, mark);
    if (again) return again;
  }
  const hold = new NoteHold(untilForgotten(client, scope, mark), at);
  // Whose text it will be, on another source. Not knowing it doesn't keep the page from opening.
  const who =
    scope === "home"
      ? undefined
      : client.call("me").then(
          (me) => me.owner_id,
          () => undefined,
        );
  const { text } = await hold.open();
  const owner = await who;
  const editor = makeId();
  return { hold, text, unsent: false, editor, release: (await claim(editor)) ?? (() => undefined), mark, owner };
}

/**
 * A new note opens. New notes that closed tabs left here are sent first. One the server refuses, say for a title
 * that is too long, is the note that opens: the person changes it, or it would wait here unseen.
 */
async function refusedNewNote(client: Client, scope: string, mark: string): Promise<NoteStart | undefined> {
  // The app sends kept texts as it starts, and holds their places meanwhile.
  await sendingEnded();
  for (const { editor, entry } of unsentNotes<KeptNote>(scope).reverse()) {
    if (!isNew(entry.kept)) continue;
    const release = await claim(editor);
    if (!release) continue;
    try {
      await send(client, scope, editor);
    } catch (e) {
      const again = isRefused(e) && goOn(client, scope, editor, release, mark);
      if (again) return again;
    }
    release();
  }
  return undefined;
}

export class NoteSession {
  private chain: Promise<void> = Promise.resolve();
  private dirty: boolean;
  private busy = 0;
  private failed: unknown;
  private strip: NoteStrip | undefined;
  /** Every file this editor holds, also one whose place in the text was deleted: Undo can bring it back. */
  private files: FileRef[];
  private readonly going = new NoteFiles();
  private saveTimer: ReturnType<typeof setTimeout> | undefined;
  private storeTimer: ReturnType<typeof setTimeout> | undefined;
  private retryTimer: ReturnType<typeof setTimeout> | undefined;
  private retryAfter = RETRY_FIRST_MS;
  private closed = false;
  /** A text is on its way, and the server hasn't said that it has it. */
  private sending = false;
  /** This browser has what the server doesn't. False when its storage is full or blocked. */
  private kept = true;
  /** News came that nothing has looked at yet. */
  private news = false;
  /** The editor's name in this browser's storage, and what this page last read or wrote there. */
  private editor: string;
  private stored: string | undefined;
  /** Without locks: how many writes this editor has named, and what their names start with. */
  private writes = 0;
  private readonly own: string;
  /** Closed with its last text stored, which is from then on whoever's goes on from it. Without locks nothing else says so. */
  private handedOver = false;

  constructor(
    private readonly o: { scope: string; paper: NotePaper; show: (view: NoteView) => void; onSaved?: () => void },
    private readonly start: NoteStart,
  ) {
    this.files = start.text.files;
    this.editor = start.editor;
    this.stored = start.stored;
    // A text taken up here may still be another page's too, which goes on under that name.
    this.own = start.stored === undefined ? start.editor : editorId();
    this.going.of(this.files, start.text.body);
    this.dirty = start.unsent;
    if (start.hold.old) o.paper.setReadOnly(true);
    this.render();
    if (this.dirty) void this.flush().catch(() => undefined);
  }

  get hold(): NoteHold {
    return this.start.hold;
  }

  /** The person typed. */
  changed(): void {
    if (this.closed) return;
    this.dirty = true;
    this.render();
    clearTimeout(this.storeTimer);
    this.storeTimer = setTimeout(() => this.store(), STORE_AFTER_MS);
    clearTimeout(this.saveTimer);
    this.saveTimer = setTimeout(() => void this.flush().catch(() => undefined), SAVE_AFTER_MS);
  }

  /** The files this editor holds now. */
  attached(): FileRef[] {
    return this.files;
  }

  /** A picture was attached. */
  setFiles(files: FileRef[]): void {
    this.files = files;
    this.changed();
  }

  /** Whether closing the page now would lose text: the server doesn't have it, and this browser can't keep it. */
  wouldLose(): boolean {
    this.store();
    return !this.over && !this.kept && (this.dirty || this.sending);
  }

  /** Saves now what is not saved. */
  flush(): Promise<void> {
    clearTimeout(this.saveTimer);
    // With nothing to save, it is waiting to read again.
    if (this.dirty) clearTimeout(this.retryTimer);
    return this.run(true);
  }

  /** The server says the note changed: looks, and brings in what is new. */
  heard(): void {
    // Something of mine waits: its save meets the change. What is under way may have been answered before it.
    if (this.closed || this.dirty || this.news) return;
    this.news = true;
    void this.run(false).catch(() => undefined);
  }

  /** Leaving the page or hiding the tab: the text is kept here, sent, and the server asked to keep a version. */
  leave(): Promise<void> {
    this.store();
    const saved = this.flush().catch(() => undefined);
    const kept = this.chain.then(async () => {
      if (this.dirty || this.over) return;
      await this.hold.keep();
      this.render();
    });
    this.chain = kept;
    return saved.then(() => kept);
  }

  /** Saves what was typed, throwing when that fails, and gives the text the server has: before a version is put back. */
  async saved(): Promise<DraftText> {
    await this.flush();
    if (this.dirty) throw new Error("What you typed isn't saved yet.");
    await this.leave();
    return this.current();
  }

  /** "Use this text" on the strip of an earlier draft. */
  useOld(): Promise<void> {
    return this.choose((mine) => this.hold.useOld(mine));
  }

  /** "Discard" there. */
  discardOld(): Promise<void> {
    return this.choose((mine) => this.hold.discardOld(mine));
  }

  private async choose(how: (mine: DraftText) => Promise<DraftText>): Promise<void> {
    await this.inTurn(async () => {
      const mine = this.current();
      let text: DraftText;
      try {
        text = await how(mine);
      } catch (e) {
        // Something changed since the choice was offered: it is shown, and the choice stays open.
        if (e instanceof NoteWaits && e.text) await this.takeIn(e.text);
        this.render();
        throw e;
      }
      this.o.paper.setReadOnly(false);
      // What was typed before the choice may not be saved by it.
      this.dirty = !this.hold.has(text);
      await this.takeIn(text);
      this.settle();
    });
    if (this.dirty) await this.flush().catch(() => undefined);
  }

  /** Deletes a note that has no version yet, with what was typed. False once it has one. */
  async deleteNew(): Promise<boolean> {
    clearTimeout(this.saveTimer);
    clearTimeout(this.retryTimer);
    await this.chain;
    if (!(await this.hold.deleteNew())) return false;
    this.dirty = false;
    this.settle();
    return true;
  }

  hideStrip(): void {
    this.strip = undefined;
    this.render();
  }

  /** Writes the unsaved text to this browser now. */
  store(): void {
    clearTimeout(this.storeTimer);
    if (this.over || this.handedOver || !(this.dirty || this.sending)) return;
    const text = this.current();
    const kept: KeptNote = { text, state: this.hold.snapshot(text) };
    const { owner } = this.start;
    const { scope } = this.o;
    const entry = { scope, note: noteKey(kept.state), kept, at: Date.now(), ...(owner && { owner }) };
    const stored = tabLocks() ? keepUnsentNote(this.editor, entry) : this.keepApart(entry);
    this.kept = stored !== undefined;
    this.stored = stored ?? this.stored;
  }

  /**
   * Without locks another page may go on from the same stored text, or be about to remove it as sent. So a name is
   * written once: what is removed under it is never newer than what was read. The one before goes after this one is there.
   */
  private keepApart(entry: UnsentNote<KeptNote>): string | undefined {
    const { scope } = this.o;
    const name = `${this.own}.${++this.writes}`;
    const stored = keepUnsentNote(name, entry);
    if (stored !== undefined) {
      dropUnsentNote(scope, this.editor, this.stored);
      this.editor = name;
      return stored;
    }
    // No room for both: in the place of the one before, while that is still this page's.
    const there = storedNote(scope, this.editor);
    return there !== undefined && there === this.stored ? keepUnsentNote(this.editor, entry) : undefined;
  }

  /** Signed out, or somebody else is signed in: what is typed here is not theirs to keep or to send. */
  private get over(): boolean {
    return forgottenMark(this.o.scope) !== this.start.mark;
  }

  /** The page is gone. What is not saved stays in the browser, and is sent when the note or the app opens again. */
  close(): void {
    this.store();
    this.handedOver = !tabLocks() && (this.dirty || this.sending) && this.kept;
    this.closed = true;
    for (const t of [this.saveTimer, this.storeTimer, this.retryTimer]) clearTimeout(t);
    void this.chain.finally(() => {
      this.start.release();
      // Nobody is left to try again here: the app does, while it is open.
      if (this.dirty) noteLeft();
    });
  }

  private current(): DraftText {
    const text = this.o.paper.text();
    return { ...text, files: this.going.of(this.files, text.body) };
  }

  private run(save: boolean): Promise<void> {
    return this.inTurn(() => this.once(save));
  }

  /** One thing at a time asks the server. */
  private inTurn(f: () => Promise<void>): Promise<void> {
    const next = this.chain.then(f);
    this.chain = next.catch(() => undefined);
    return next;
  }

  private async once(save: boolean): Promise<void> {
    if (!save) this.news = false;
    // News waits for what is being typed: the save of it meets the change, and half a sentence isn't sent early.
    if (this.hold.old || this.over || save !== this.dirty) return;
    const mine = this.current();
    const wasDirty = this.dirty;
    // Kept before it goes: only the server's answer says that it arrived.
    this.sending = wasDirty;
    this.store();
    this.dirty = false;
    this.busy++;
    this.render();
    try {
      const out = wasDirty ? await this.hold.save(mine) : await this.hold.refresh(mine);
      this.busy--;
      this.sending = false;
      if (out.strip) this.strip = out.strip;
      this.failed = undefined;
      this.retryAfter = RETRY_FIRST_MS;
      await this.takeIn(out.text);
    } catch (e) {
      this.busy = Math.max(0, this.busy - 1);
      this.sending = false;
      this.dirty = this.dirty || wasDirty;
      if (e instanceof NoteWaits) {
        this.o.paper.setReadOnly(true);
        if (e.text) await this.takeIn(e.text);
        this.dirty = this.dirty || wasDirty;
      } else if (wasDirty) {
        this.failed = e;
        this.retrySoon();
      } else if (isGone(e)) this.failed = new DeletedElsewhere();
      else this.retrySoon();
      this.store();
      this.render();
      if (save) throw e;
      return;
    }
    this.settle();
    if (wasDirty) this.o.onSaved?.();
  }

  /** After the server took a text: nothing is kept in the browser unless more was typed since. */
  private settle(): void {
    if (this.dirty) this.store();
    else {
      clearTimeout(this.storeTimer);
      dropUnsentNote(this.o.scope, this.editor, this.stored);
    }
    this.render();
  }

  /** Brings what the hold has into the editor, around what was typed meanwhile. target: the text the server has now. */
  private async takeIn(target: DraftText): Promise<void> {
    const { shown, strip } = await this.hold.show({
      text: () => this.current(),
      apply: async (next, from) => {
        const sameWords = next.title === from.title && next.body === from.body;
        if (!sameWords && !(await this.o.paper.apply(next, from))) return false;
        this.takeFiles(next.files, from.files);
        return true;
      },
    });
    if (strip) this.strip = strip;
    if (!shown) {
      // Until it is in the editor, the note isn't saved as it looks here.
      this.dirty = true;
      this.failed ??= new Error("Couldn't show what changed elsewhere yet.");
      this.retrySoon();
      return;
    }
    if (!sameText(this.current(), target) && !this.dirty) this.changed();
  }

  /** The files after a merge, with those Undo may still ask for. */
  private takeFiles(next: FileRef[], shown: FileRef[]): void {
    const has = (files: FileRef[], f: FileRef) => files.some((x) => x.name === f.name);
    this.files = [...next, ...this.files.filter((f) => !has(next, f) && !has(shown, f))];
  }

  private retrySoon(): void {
    clearTimeout(this.retryTimer);
    // A closed page's text waits in this browser. When it can't, this page's memory is all there is: it tries on.
    if (this.closed && this.kept) return;
    this.retryTimer = setTimeout(() => {
      if (this.dirty) void this.flush().catch(() => undefined);
      else this.heard();
    }, this.retryAfter);
    this.retryAfter = Math.min(this.retryAfter * 2, RETRY_MOST_MS);
  }

  private render(): void {
    if (this.closed) return;
    this.o.show({
      status: this.failed && this.dirty ? "failed" : this.dirty || this.busy ? "saving" : "saved",
      strip: this.strip,
      old: this.hold.old,
      artifactId: this.hold.artifactId,
      draftId: this.hold.draftId,
      version: this.hold.version,
      files: this.files,
      error: this.failed,
      deleted: this.failed instanceof DeletedElsewhere,
    });
  }
}
