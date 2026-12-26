// One open note on the phone. What is typed goes into a file on the phone first, then to the note's source when the
// source can be reached. Another text that arrives meanwhile is brought into the editor around what is being typed.
// A note that lives on this phone only has no source: it ends at the file. The file never waits for the source: what is
// typed while a request is on its way is on the phone all the same.
import { retryDelay, showAhead, type DraftText, type NoteEditorText, type NoteSaved, type NoteStrip } from "@cadenza/app-state";
import { keepVersion } from "./localVersions";
import { sameFiles, sameNote, sameWords } from "./sameNote";
import type { Claim, NoteRecord, NoteStore } from "./store";

/**
 * How long typing pauses before the note is written and sent.
 * @internal Exported for its tests.
 */
export const NOTE_PAUSE_MS = 800;

/**
 * How long a phone-only note stays unchanged before its text is kept as a version to go back to.
 * @internal Exported for its tests.
 */
export const NOTE_IDLE_MS = 5 * 60_000;

/**
 * When a note whose news could not be read is read again.
 * @internal Exported for its tests.
 */
export const LOOK_AGAIN_MS = 30_000;

/** When an editor that didn't take a text from elsewhere is asked again. */
const SHOW_AGAIN_MS = 5_000;

type NoteStatus = "saved" | "saving" | "onPhone" | "failed";

/** An earlier private draft of the note, from an app before notes saved themselves. */
interface OldDraft {
  text: DraftText;
  updatedAt: number;
}

/** The note on its source, as a session uses it (NoteHold of @cadenza/app-state). */
export interface NoteLink {
  /** mine: the text the editor's was made from, when it shows one already. */
  open(mine?: DraftText): Promise<{ text: DraftText; version: number; old?: OldDraft }>;
  save(mine: DraftText): Promise<NoteSaved>;
  refresh(mine: DraftText): Promise<NoteSaved>;
  /** Brings what these gave into the editor. Until it is shown, the snapshot has it and every save brings it along. */
  show(editor: NoteEditorText): Promise<{ shown: boolean; strip?: NoteStrip }>;
  keep(): Promise<void>;
  isAbout(e: { thread?: string; ref?: string }): boolean;
  /** The earlier draft becomes the note's text, with `mine`, what was typed and not sent, brought into it. */
  useOld(mine: DraftText): Promise<DraftText>;
  /** The earlier draft goes. Gives the text to go on with: `mine`, with what was written elsewhere meanwhile. */
  discardOld(mine: DraftText): Promise<DraftText>;
  /** Whether the source has just this text: a choice may give one that is still to be sent. */
  has(text: DraftText): boolean;
  readonly artifactId: string | undefined;
  readonly version: number;
  /** An earlier draft that waits for the person's choice. */
  readonly old?: OldDraft;
  /**
   * The hold as it is kept in the file; `draftId` is the server's id of the text, once it has one. `next` is the text
   * that goes out next: after a close in the middle it may have arrived.
   */
  snapshot(next?: DraftText): object & { draftId?: string };
}

export interface SessionState {
  /** False until there is a text to show: an empty page is never shown in place of a note that didn't load. */
  loaded: boolean;
  text: DraftText;
  status: NoteStatus;
  /** Why the note is not saved or could not be opened. */
  error?: string;
  strip?: NoteStrip;
  /** The person has to choose what happens to an earlier draft; typing waits. */
  old?: OldDraft;
  artifactId?: string;
  version: number;
}

export interface SessionDeps {
  store: NoteStore;
  key: string;
  /** Absent for a note of this phone only. */
  link?: NoteLink;
  /** The note's file, when the phone has one. */
  record?: NoteRecord;
  /** True when the link was made from the file's state: it reads with refresh, not open. */
  resumed?: boolean;
  /** Brings a text into the editor that was made from `from`. False when the person typed on meanwhile. */
  apply: (next: DraftText, from: DraftText) => Promise<boolean>;
  merge: (base: DraftText, mine: DraftText, theirs: DraftText) => { text: DraftText };
  /**
   * Set for an error that says an earlier draft appeared and waits for the person's choice; `text` is then what was
   * typed, with the note's latest version brought in.
   */
  waits?: (e: unknown) => { text?: DraftText } | undefined;
  /** Whether an error says that the note is no longer on its source. */
  deleted?: (e: unknown) => boolean;
  /** Whether an error says that the source can't be reached now. */
  away: (e: unknown) => boolean;
  errorText: (e: unknown) => string;
  now: () => number;
  setTimer: (f: () => void, ms: number) => unknown;
  clearTimer: (t: unknown) => void;
  onChange: (state: SessionState) => void;
}

const EMPTY: DraftText = { title: "", body: "", files: [] };

const isEmpty = (t: DraftText) => !t.title.trim() && !t.body.trim() && t.files.length === 0;

const DELETED = "This note was deleted somewhere else. What you write here now becomes a new note.";
const CLOSED = "You signed out, so nothing more of this note is kept or sent.";

export class NoteSession {
  state: SessionState = { loaded: false, text: EMPTY, status: "saved", version: 0 };
  private readonly claim: Claim;
  /** The note has a file on the phone. */
  private hasFile: boolean;
  /** The text the server last confirmed: what is typed differs from it until it is sent. */
  private confirmed: DraftText | undefined;
  private pause: unknown;
  /** Keeps a version of a phone-only note, or reads one of a source again. */
  private idle: unknown;
  private closed = false;
  private moved = false;
  /** The note is gone from its source, and nothing was typed since. */
  private deleted = false;
  /** Something changed on the source that nothing has read yet. */
  private news = false;
  /** A save failed because the source was away: the next sign of it sends again. */
  private waiting = false;
  /** Tries again by itself while the source is away: a short gap may be over before anything else notices it. */
  private again: unknown;
  private tries = 0;

  constructor(private readonly d: SessionDeps) {
    this.claim = d.store.claim(d.key);
    this.hasFile = !!d.record;
  }

  private get local(): boolean {
    return !this.d.link;
  }

  /** The source has not confirmed what is in the editor. */
  private get dirty(): boolean {
    return !this.confirmed || !sameNote(this.confirmed, this.state.text);
  }

  private set(patch: Partial<SessionState>): void {
    this.state = { ...this.state, ...patch };
    if (!this.closed) this.d.onChange(this.state);
  }

  /** Shows the phone's file at once, then reads the note from its source. */
  start(): Promise<void> {
    const { record } = this.d;
    if (record) {
      if (!record.unsent) this.confirmed = record.text;
      this.set({
        loaded: true,
        text: record.text,
        status: this.local || record.unsent ? "onPhone" : "saved",
        artifactId: record.artifactId,
      });
    } else if (this.local) {
      this.set({ loaded: true, status: "onPhone" });
    }
    if (this.local) return Promise.resolve();
    this.news = !!record && !!this.d.resumed;
    // A file with text the source never confirmed is sent: only reading would leave it on the phone.
    return this.request(() => (this.news ? this.look() : this.read()));
  }

  private async read(): Promise<void> {
    const link = this.d.link;
    if (!link) return;
    try {
      const got = await link.open(this.state.loaded ? (this.confirmed ?? EMPTY) : undefined);
      this.reached();
      this.confirmed = got.text;
      if (this.state.loaded) await this.show(link);
      else this.set({ loaded: true, text: got.text });
      this.set({ status: "saved", error: undefined, old: got.old, artifactId: link.artifactId, version: link.version });
      if (this.news) await this.look();
    } catch (e) {
      // Without the source and without a file there is nothing to show, and nothing is typed into an empty page.
      if (this.state.loaded && this.d.away(e)) this.set({ status: "onPhone" });
      else this.set({ status: "failed", error: this.d.errorText(e) });
      if (!this.state.loaded && this.d.away(e)) this.tryAgain();
    }
  }

  /** Asks once more after a pause, which grows with each try. */
  private tryAgain(): void {
    this.d.clearTimer(this.again);
    if (!this.closed) this.again = this.d.setTimer(() => this.retry(), retryDelay(this.tries++));
  }

  /** The source answered, or nobody waits for it here any more. */
  private reached(): void {
    this.d.clearTimer(this.again);
    this.again = undefined;
    this.tries = 0;
  }

  /** The editor's text changed. */
  typed(text: DraftText): void {
    if (!this.state.loaded || this.closed || this.state.old) return;
    if (sameNote(text, this.state.text)) return;
    this.set({ text, status: "saving", error: undefined });
    this.stopPause();
    this.pause = this.d.setTimer(() => void this.flush().catch(() => undefined), NOTE_PAUSE_MS);
    if (this.local) {
      this.d.clearTimer(this.idle);
      this.idle = this.d.setTimer(() => void this.keepLocal(), NOTE_IDLE_MS);
    }
  }

  /** Writes what is typed to the phone now and sends it. Resolves when the file is written; rejects when it can't be. */
  flush(): Promise<void> {
    this.stopPause();
    const wrote = this.write();
    if (!this.local) this.later(() => wrote.catch(() => undefined).then(() => this.send()));
    return wrote;
  }

  /** The source can be reached again, or the person asks to try again. */
  retry(): void {
    if (this.closed) return;
    const { loaded, status } = this.state;
    // By its turn an earlier read may have shown the note, and somebody types in it.
    if (!loaded) this.later(() => (this.state.loaded ? this.look() : this.read()));
    else if (this.waiting || status === "failed") void this.flush().catch(() => undefined);
  }

  /** Whether an event of the source is about this note. */
  isAbout(e: { thread?: string; ref?: string }): boolean {
    return !!this.d.link?.isAbout(e);
  }

  /** Something changed on the source: another device, or an agent's version. */
  changed(): void {
    if (this.closed || this.local || this.state.old) return;
    this.news = true;
    if (!this.state.loaded) return;
    this.later(() => this.look());
  }

  /**
   * Reads what is new. What is typed and not sent goes first: its save meets the change, a read would call it sent.
   * While somebody types, the end of the pause does either.
   */
  private look(): Promise<void> {
    return this.pause === undefined || !this.dirty ? this.send() : Promise.resolve();
  }

  /** The app goes to the background, or Vim's :w: the file is written now, and the text is kept as a version. */
  async keep(): Promise<void> {
    await this.flush().catch(() => undefined);
    if (this.local) return this.keepLocal();
    this.later(() => this.keepOnSource());
  }

  /**
   * The person leaves the note. Resolves once the text is on the phone; sending goes on after that. Rejects when the
   * file could not be written: the text is then only in the editor.
   */
  async leave(): Promise<void> {
    if (this.moved) return;
    this.d.clearTimer(this.idle);
    await this.flush();
    this.closed = true;
    this.reached();
    if (this.local) await this.keepLocal();
    else this.later(() => this.keepOnSource());
  }

  /** The note's file went elsewhere (it was moved): nothing more is written here, also not on leaving. */
  gone(): void {
    this.stopPause();
    this.d.clearTimer(this.idle);
    this.reached();
    this.closed = true;
    this.moved = true;
  }

  /** "Use this text": the earlier draft becomes the note's text. */
  useOld(): Promise<void> {
    return this.choose((link) => link.useOld(this.state.text));
  }

  /** "Discard": the earlier draft is deleted, and what was typed before it appeared goes on. */
  discardOld(): Promise<void> {
    return this.choose((link) => link.discardOld(this.state.text));
  }

  private choose(f: (link: NoteLink) => Promise<DraftText>): Promise<void> {
    return this.request(async () => {
      const link = this.d.link;
      if (!link || !this.state.old) return;
      try {
        const text = await f(link);
        // What was typed before the choice may not be sent by it.
        this.confirmed = link.has(text) ? text : undefined;
        this.set({ old: undefined, error: undefined });
        await this.show(link);
        await (this.dirty ? this.send() : this.settle(link));
      } catch (e) {
        // Something changed since the choice was offered: what was written elsewhere is shown, and the choice stays open.
        await this.show(link);
        this.set({ old: link.old ?? this.state.old, error: this.d.errorText(e) });
      }
    });
  }

  /** Puts an earlier text of a phone-only note back; the text it replaces is kept as a version first. */
  async putBack(text: DraftText): Promise<void> {
    if (!this.local) return;
    // Also what is typed and not written yet.
    await this.write();
    await this.keepLocal();
    await showAhead(this.editor, { from: this.state.text, text });
    await this.write();
    await this.keepLocal();
  }

  dismissStrip(): void {
    this.set({ strip: undefined });
  }

  private stopPause(): void {
    this.d.clearTimer(this.pause);
    this.pause = undefined;
  }

  /** For work nobody waits for: what goes wrong in it is on the screen, not lost. */
  private later(f: () => Promise<void>): void {
    this.request(f).catch((e: unknown) => this.set({ status: "failed", error: this.d.errorText(e) }));
  }

  /**
   * What asks the source, one after another, also after a page that had this note before. A page whose claim is over
   * asks nothing more: the file is another page's by then, or another person is signed in.
   */
  private request(f: () => Promise<void>): Promise<void> {
    return this.d.store.request(this.d.key, async () => {
      if (!this.moved && this.d.store.holds(this.claim)) await f();
    });
  }

  /** A new note that nobody wrote in is not a note yet. */
  private get nothingYet(): boolean {
    return !this.hasFile && isEmpty(this.state.text) && (!this.confirmed || isEmpty(this.confirmed));
  }

  /** Writes the note's file as it stands now. */
  private async write(): Promise<void> {
    if (this.moved || !this.state.loaded || this.nothingYet || (this.deleted && !this.dirty)) return;
    let held: boolean;
    let text = this.state.text;
    try {
      held = await this.d.store.write(this.claim, (kept) => {
        text = this.state.text;
        return this.fileFrom(kept, text);
      });
    } catch (e) {
      this.set({ status: "failed", error: this.d.errorText(e) });
      throw e;
    }
    if (!held) return this.set({ status: "failed", error: CLOSED });
    this.hasFile = true;
    if (this.local) this.set({ status: sameNote(this.state.text, text) ? "onPhone" : "saving", error: undefined });
  }

  /** The file for `text`: what is kept, when that says the same. */
  private fileFrom(kept: NoteRecord | undefined, text: DraftText): NoteRecord {
    const link = this.d.link;
    const unsent = this.dirty;
    const state = link?.snapshot(unsent ? text : undefined);
    const sameText = !!kept && sameNote(kept.text, text);
    const sameState = () =>
      kept?.unsent === unsent && kept.artifactId === link?.artifactId && JSON.stringify(kept.state) === JSON.stringify(state);
    if (kept && sameText && (!link || sameState())) return kept;
    return {
      ...kept,
      key: this.d.key,
      text,
      updatedAt: sameText ? kept.updatedAt : this.d.now(),
      ...(link && { unsent, state, artifactId: link.artifactId, draftId: state?.draftId }),
    };
  }

  private send(): Promise<void> {
    if (!this.state.loaded || this.state.old) return Promise.resolve();
    if (this.news && !this.dirty) return this.exchange("refresh");
    if (this.nothingYet) return Promise.resolve();
    if (this.dirty) return this.exchange("save");
    this.set({ status: "saved" });
    return Promise.resolve();
  }

  /** Saves or reads, and brings what the server has into the editor and the file. */
  private async exchange(how: "save" | "refresh"): Promise<void> {
    const link = this.d.link;
    if (!link) return;
    this.news = false;
    // From here on the source may have this text: going back to the one before is a change to send too.
    if (how === "save") this.confirmed = undefined;
    let out: NoteSaved;
    try {
      out = await link[how](this.state.text);
    } catch (e) {
      return this.refused(link, how, e);
    }
    this.waiting = false;
    this.reached();
    this.deleted = false;
    this.confirmed = out.text;
    if (out.strip) this.set({ strip: out.strip });
    await this.show(link);
    await this.settle(link);
  }

  private async refused(link: NoteLink, how: "save" | "refresh", e: unknown): Promise<void> {
    const waits = this.d.waits?.(e);
    if (waits) {
      // An older app saved a private draft meanwhile. The person chooses; what was typed stays in the editor and here.
      this.confirmed = how === "save" ? undefined : (waits.text ?? this.state.text);
      await this.show(link);
      await this.settle(link);
      return this.set({ old: link.old, ...(this.dirty && { status: "onPhone" }) });
    }
    this.waiting = this.d.away(e);
    if (how === "save") {
      this.set(this.waiting ? { status: "onPhone" } : { status: "failed", error: this.d.errorText(e) });
      if (this.waiting) this.tryAgain();
    } else if (this.d.deleted?.(e)) {
      this.deleted = true;
      this.hasFile = false;
      if (!this.dirty) await this.d.store.removeClaimed(this.claim).catch(() => undefined);
      this.set({ error: DELETED, artifactId: undefined });
    } else {
      // Any other read that failed changes nothing about what is saved.
      this.d.clearTimer(this.idle);
      this.idle = this.d.setTimer(() => this.changed(), LOOK_AGAIN_MS);
    }
  }

  /** After the source answered: the file and the screen say what is sent and what is not. */
  private async settle(link: NoteLink): Promise<void> {
    await this.write().catch(() => undefined);
    this.set({ status: this.dirty ? "saving" : "saved", error: undefined, artifactId: link.artifactId, version: link.version });
  }

  /** The editor, or the file alone once the note was left: nobody types any more, but what was typed last stays. */
  private readonly editor: NoteEditorText = {
    text: () => this.state.text,
    apply: async (next, from) => {
      const took = (!this.closed && (await this.d.apply(next, from))) || (this.closed && sameNote(this.state.text, from));
      if (took) this.state = { ...this.state, text: this.afterApply(next, from) };
      return took;
    },
  };

  /** Brings what the link has and the editor doesn't into the editor. What isn't taken now is offered again soon. */
  private async show(link: NoteLink): Promise<void> {
    const { shown, strip } = await link.show(this.editor);
    if (strip) this.set({ strip });
    if (shown || this.closed) return;
    this.d.clearTimer(this.idle);
    this.idle = this.d.setTimer(() => this.changed(), SHOW_AGAIN_MS);
  }

  /** What the note is once the editor took `next`: the editor tells of it too, and of letters typed right after it. */
  private afterApply(next: DraftText, from: DraftText): DraftText {
    const now = this.state.text;
    const files = sameFiles(now, from) ? next.files : this.d.merge(from, now, next).text.files;
    return { ...(sameWords(now, from) ? next : now), files };
  }

  private async keepOnSource(): Promise<void> {
    const link = this.d.link;
    if (!link || !this.hasFile || this.dirty || this.waiting || this.state.old) return;
    await link.keep().catch(() => undefined);
    // The keep gives a new note its place in the library: who can read it is known by that, and its file is found by it.
    this.set({ artifactId: link.artifactId, version: link.version });
    await this.write().catch(() => undefined);
  }

  private async keepLocal(): Promise<void> {
    if (!this.local || this.moved) return;
    await this.d.store.write(this.claim, (kept) => kept && keepVersion(kept, this.d.now())).catch(() => undefined);
  }
}
