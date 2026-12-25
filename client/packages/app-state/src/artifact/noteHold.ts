// One open editor's hold on a note that saves itself, on the web and the phone: reading it, saving what was typed, and
// going on when the server has another text by then. That text is merged by line and mine stay; nobody is asked.
// It keeps nothing on the device: snapshot says what to store beside the text.
import type { Client } from "@cadenza/app-transport";
import type { DraftOutput, MadeBy, NoteDraft, ThreadView } from "@cadenza/app-transport/api";
import { hasKind, isGone, latestOf, madeUpId, mayHaveArrived, sameText, type DraftText } from "./draftTexts.ts";
import { mergeNote } from "./noteMerge.ts";
import { mergeStrip, type NoteStrip } from "./noteWords.ts";
import { withoutBorrowedTitle } from "./noteTitle.ts";

/** What to store beside text kept on the device, to go on from it later. */
export interface NoteHoldState {
  artifactId?: string;
  draftId?: string;
  newId: string;
  revision: number;
  baseVersion: number;
  /** The last text the server confirmed to this editor. */
  base: DraftText;
  /** A text whose save got no answer: it may be on the server, and then it is this editor's own. */
  unanswered?: DraftText;
  ahead?: Ahead;
  onlyYou?: boolean;
}

/**
 * The other side's text is brought in, but the editor doesn't show it yet: the save of it failed, or the editor waits.
 * What the editor has was made from `from`; `text` is the same with the other side's lines.
 */
interface Ahead {
  from: DraftText;
  text: DraftText;
  strip?: NoteStrip;
}

/** A draft from before notes saved themselves, on a note: private text agents have not seen. */
export interface OldDraft {
  text: DraftText;
  updatedAt: number;
}

export interface NoteSaved {
  /** What the server has now. When it is not what was given, the editor takes it. */
  text: DraftText;
  /** Lines of both were changed, and mine stayed. */
  strip?: NoteStrip;
}

/** An older app's private draft is on the note: the person chooses before anything is saved (old). */
export class NoteWaits extends Error {
  /** text is mine with the note's latest version brought in: the editor shows it while the choice is open. */
  constructor(
    readonly text?: DraftText,
    message = "An earlier draft of this note waits for your choice.",
  ) {
    super(message);
    this.name = "NoteWaits";
  }
}

const EMPTY: DraftText = { title: "", body: "", files: [] };

/** How often one save merges and tries again before it gives up for now, and one read starts over. */
const TRIES = 6;

const CHOOSE_AGAIN = "This canvas changed while you chose. Look at it, then choose again.";

type Waiting = OldDraft & { id: string; revision: number };

interface Now {
  theirs: DraftText;
  old?: Waiting;
  draft?: NoteDraft;
  version: number;
  view: ThreadView;
}

export class NoteHold {
  private id: string | undefined;
  private canvas: string | undefined;
  private newId: string;
  private revision = 0;
  private baseVersion = 0;
  private base: DraftText = EMPTY;
  private onlyYou: boolean;
  private waiting: Waiting | undefined;
  private unanswered: DraftText | undefined;
  private ahead: Ahead | undefined;

  constructor(
    private readonly client: Client,
    at: { artifactId?: string; draftId?: string; onlyYou?: boolean } = {},
    private readonly random = (bytes: number): Uint8Array => globalThis.crypto.getRandomValues(new Uint8Array(bytes)),
  ) {
    this.canvas = at.artifactId;
    this.id = at.draftId;
    this.onlyYou = !!at.onlyYou;
    this.newId = madeUpId(random);
  }

  /** Goes on from what snapshot gave, after the page or the app was closed. */
  static from(client: Client, state: NoteHoldState, random?: (bytes: number) => Uint8Array): NoteHold {
    const hold = new NoteHold(client, state, random);
    hold.newId = state.newId;
    hold.revision = state.revision;
    hold.baseVersion = state.baseVersion;
    hold.base = state.base;
    hold.unanswered = state.unanswered;
    hold.ahead = state.ahead;
    return hold;
  }

  /**
   * What to store beside the text. next: that text goes to the server now, so after a close in the middle it may be
   * there, and then it is this editor's own.
   */
  snapshot(next?: DraftText): NoteHoldState {
    const unanswered = this.unanswered ?? next;
    return {
      artifactId: this.canvas,
      draftId: this.id,
      newId: this.newId,
      revision: this.revision,
      baseVersion: this.baseVersion,
      base: this.base,
      ...(unanswered && { unanswered }),
      ...(this.ahead && { ahead: this.ahead }),
      ...(this.onlyYou && { onlyYou: true }),
    };
  }

  /** What is being written, once the server has it. */
  get draftId(): string | undefined {
    return this.id;
  }

  /** The note, once it has a version. */
  get artifactId(): string | undefined {
    return this.canvas;
  }

  /** The version the text counts as made from. */
  get version(): number {
    return this.baseVersion;
  }

  /** The earlier draft that waits for a choice, if any. */
  get old(): OldDraft | undefined {
    return this.waiting;
  }

  /** Reads the note: the text now, or an empty page for a new one. */
  async open(): Promise<{ text: DraftText; version: number; old?: OldDraft }> {
    if (!this.canvas && this.id) {
      const d = await this.client.call("draft", { params: { id: this.id } });
      if (d.artifact_id) {
        // Its note has versions by now, and an older app's private text may wait beside them: opened as the note is.
        this.canvas = d.artifact_id;
        this.id = undefined;
      } else {
        this.revision = d.revision;
        this.baseVersion = d.base_version ?? 0;
        this.base = { title: d.title, body: d.body, files: d.files };
      }
    }
    if (!this.canvas) return { text: this.base, version: this.baseVersion };
    this.follow(await this.readNow());
    return { text: this.base, version: this.baseVersion, old: this.waiting };
  }

  /** Saves mine. Refused because the server has another text, it merges and saves again. */
  async save(mine: DraftText): Promise<NoteSaved> {
    if (this.waiting) throw new NoteWaits();
    let text = mine;
    let strip: NoteStrip | undefined;
    if (this.ahead) {
      // The editor never got what an earlier save brought in: without it here, this save would take it out again.
      text = mergeNote(this.ahead.from, mine, this.ahead.text).text;
      strip = this.ahead.strip;
      this.notShown(mine, text, strip);
    }
    for (let tries = 0; ; tries++) {
      try {
        text = await this.send(text);
        break;
      } catch (e) {
        if (tries >= TRIES) throw e;
        if (isGone(e) && (this.id || this.canvas)) {
          this.startAnew(!this.id);
          // Who could read the note that is gone isn't known any more: what goes on is for the person only.
          if (!this.canvas) this.onlyYou = true;
          continue;
        }
        if (!hasKind(e, "conflict")) throw e;
        const met = await this.meet(text, e);
        if (!met) throw e;
        strip = met.strip ?? strip;
        text = met.text;
        if (met.same) break;
        this.notShown(mine, text, strip);
      }
    }
    this.ahead = undefined;
    return { text, strip };
  }

  /**
   * Remembers that the editor still has `from` where this hold goes on from `text`, so the next save brings the
   * difference in again, also after a restart. shown() ends it.
   */
  notShown(from: DraftText, text: DraftText, strip?: NoteStrip): void {
    this.ahead = { from, text, ...(strip && { strip }) };
  }

  shown(): void {
    this.ahead = undefined;
  }

  /**
   * Something changed on the server: brings it in, and writes only when mine holds more than it. When the server's
   * text is the one this editor last saved, mine comes back as it is, unsent letters and all: save those first.
   */
  async refresh(mine: DraftText): Promise<NoteSaved> {
    if (this.waiting) return { text: mine };
    if (this.ahead) return this.save(mine);
    if (!this.canvas && this.id) await this.findCanvas(this.id);
    if (!this.canvas) return { text: mine };
    const now = await this.readNow();
    if (this.isHere(now)) {
      // The same text may be a version by now.
      this.baseVersion = now.draft?.base_version || now.version;
      return { text: mine };
    }
    const met = this.merge(mine, now);
    if (met.same) return { text: met.text, strip: met.strip };
    this.notShown(mine, met.text, met.strip);
    return this.save(mine);
  }

  /** Asks the server to keep the text as a version now: on leaving. It never throws; the server keeps it later anyway. */
  async keep(): Promise<void> {
    if (!this.id || this.waiting) return;
    try {
      const out = await this.client.call("draft-publish", {
        params: { id: this.id },
        query: { revision: this.revision, keep: true },
        keepalive: true,
      });
      if (out.artifact_id) this.canvas = out.artifact_id;
      if (out.version) this.baseVersion = out.version;
    } catch {
      // Kept after five quiet minutes all the same.
    }
  }

  /**
   * A new note starts Hidden and Only you, or not. False when it is too late: the server reads this on the first save,
   * and that one is on its way or arrived.
   */
  startOnlyYou(on: boolean): boolean {
    if (this.id || this.canvas || this.unanswered) return false;
    this.onlyYou = on;
    return true;
  }

  /** Deletes a note that has no version yet. False, and nothing is deleted, once it has one: that is the artifact's Delete. */
  async deleteNew(): Promise<boolean> {
    if (!this.canvas) await this.findUnanswered();
    if (this.canvas) return false;
    if (this.id) {
      try {
        await this.client.call("draft-discard", { params: { id: this.id }, query: { revision: this.revision } });
      } catch (e) {
        if (!isGone(e)) throw e;
      }
    }
    this.startAnew(true);
    return true;
  }

  /**
   * "Use this text": the earlier draft goes on as the note's text, with what was typed here since. When the note or the
   * draft changed since the person looked, nothing is saved: NoteWaits has the text to show, and the choice stays open.
   */
  async useOld(mine?: DraftText): Promise<DraftText> {
    const old = this.waiting;
    if (!old) return mine ?? this.base;
    const text = mine ? mergeNote(this.base, mine, old.text).text : old.text;
    try {
      this.waiting = undefined;
      const said = this.unanswered;
      this.unanswered = text;
      const out = await this.client
        .call("draft-save", { body: { id: old.id, ...text, revision: old.revision, base_version: this.baseVersion, live: true } })
        .catch((e: unknown) => {
          if (!mayHaveArrived(e)) this.unanswered = said;
          throw e;
        });
      this.saved(out, text);
      return text;
    } catch (e) {
      this.waiting = old;
      return this.chooseAgain(e, mine);
    }
  }

  /** "Discard": the earlier draft goes; one already gone counts as discarded. Gives the text to go on with. */
  async discardOld(mine?: DraftText): Promise<DraftText> {
    const old = this.waiting;
    if (old) {
      try {
        await this.client.call("draft-discard", { params: { id: old.id }, query: { revision: old.revision } });
      } catch (e) {
        if (!isGone(e)) return this.chooseAgain(e, mine);
      }
      this.waiting = undefined;
      this.id = undefined;
      this.revision = 0;
      this.newId = madeUpId(this.random);
    }
    return mine ?? this.base;
  }

  /** A choice was refused because something changed since it was offered: the note is read again, and mine kept. */
  private async chooseAgain(e: unknown, mine = this.base): Promise<DraftText> {
    if (!hasKind(e, "conflict") && !isGone(e)) throw e;
    const now = await this.readNow();
    const own = this.unanswered && !now.old && sameText(this.unanswered, now.theirs);
    const text = own ? now.theirs : mergeNote(this.base, mine, now.theirs).text;
    this.follow(now);
    // Somebody else used or discarded the draft: nothing is left to choose.
    if (this.waiting) throw new NoteWaits(text, CHOOSE_AGAIN);
    return text;
  }

  /** A new note the server kept by itself has its first version, and with it a canvas. */
  private async findCanvas(id: string): Promise<void> {
    const d = await this.client.call("draft", { params: { id } });
    if (d.artifact_id) this.canvas = d.artifact_id;
  }

  /** A first save without an answer may have made the note: then this is its draft, or its canvas. */
  private async findUnanswered(): Promise<void> {
    if (this.id || !this.unanswered) return;
    try {
      const d = await this.client.call("draft", { params: { id: this.newId } });
      this.id = d.id;
      this.revision = d.revision;
      if (d.artifact_id) this.canvas = d.artifact_id;
    } catch (e) {
      if (!isGone(e)) throw e;
    }
  }

  /** Sends text and gives it back as the server has it: under its new name when the note was renamed elsewhere. */
  private async send(text: DraftText): Promise<DraftText> {
    const first = !this.id;
    // Set before the answer: whoever stores the state meanwhile knows that this text may be on the server.
    const before = this.unanswered;
    this.unanswered = text;
    const out = await this.client
      .call("draft-save", {
        body: {
          ...(first ? { new_id: this.newId, artifact_id: this.canvas } : { id: this.id }),
          ...text,
          revision: this.revision,
          base_version: this.baseVersion,
          live: true,
          // A title nobody touched here follows a rename. A note without one isn't asked about: it is named by its text.
          ...(first && this.canvas && this.base.title && { base_title: this.base.title }),
          ...(first && !this.canvas && this.onlyYou && { only_you: true }),
        },
        keepalive: true,
      })
      .catch((e: unknown) => {
        if (!mayHaveArrived(e)) this.unanswered = before;
        throw e;
      });
    const renamed = first && this.canvas && !!out.title && text.title === this.base.title;
    return this.saved(out, renamed ? { ...text, title: out.title ?? text.title } : text);
  }

  private saved(out: DraftOutput, text: DraftText): DraftText {
    this.unanswered = undefined;
    this.id = out.id;
    this.revision = out.revision;
    if (out.artifact_id) this.canvas = out.artifact_id;
    if (out.base_version) this.baseVersion = out.base_version;
    this.base = text;
    return text;
  }

  /** The next save starts a new draft: of the note, or of a new note when the note is gone too. */
  private startAnew(noteGone: boolean): void {
    if (noteGone) {
      this.canvas = undefined;
      this.baseVersion = 0;
    }
    this.id = undefined;
    this.revision = 0;
    this.newId = madeUpId(this.random);
  }

  /** After a refusal: the text now, merged with mine. Nothing when the refusal was about something else. */
  private async meet(mine: DraftText, e: unknown): Promise<{ text: DraftText; same: boolean; strip?: NoteStrip } | undefined> {
    const named = (e as { artifactId?: string }).artifactId;
    if (named) this.canvas = named;
    if (this.canvas) {
      const now = await this.readNow();
      if (this.isHere(now)) return undefined;
      return this.merge(mine, now);
    }
    // A new note: an earlier try of this save arrived, or the same draft is open elsewhere.
    const at = this.id ?? this.newId;
    const d = await this.client.call("draft", { params: { id: at } }).catch((gone: unknown) => {
      if (!isGone(gone)) throw gone;
      return undefined;
    });
    if (!d || (this.id && d.revision === this.revision)) return undefined;
    if (d.artifact_id) {
      // It is a note with versions by now, and is read as one: an older app's private text may be in the draft. A text
      // under an id only this editor has began as an earlier try of its own.
      this.canvas = d.artifact_id;
      if (!this.id && this.unanswered) this.base = this.unanswered;
      return this.merge(mine, await this.readNow());
    }
    const theirs = { title: d.title, body: d.body, files: d.files };
    // Under an id only this editor has, the text there is an earlier try of its own.
    const own = !this.id || (this.unanswered && sameText(this.unanswered, theirs));
    // An app from before notes wrote into this new note: the server keeps no version of that text, so where both
    // changed the same lines, its lines stay under mine.
    const merged = own ? { text: mine, clashes: 0 } : mergeNote(this.base, mine, theirs, !d.live);
    this.id = d.id;
    this.revision = d.revision;
    this.base = theirs;
    const strip = merged.clashes ? mergeStrip(undefined, this.baseVersion) : undefined;
    return { text: merged.text, same: sameText(merged.text, theirs), strip };
  }

  private merge(mine: DraftText, now: Now): { text: DraftText; same: boolean; strip?: NoteStrip } {
    // An earlier save of this editor that arrived without its answer is no one else's text.
    const own = this.unanswered && sameText(this.unanswered, now.theirs);
    const merged = mergeNote(own ? now.theirs : this.base, mine, now.theirs);
    this.follow(now);
    if (this.waiting) {
      this.ahead = undefined;
      throw new NoteWaits(merged.text);
    }
    const strip = merged.clashes ? mergeStrip(madeBy(now.view, this.baseVersion), this.baseVersion) : undefined;
    return { text: merged.text, same: sameText(merged.text, now.theirs), strip };
  }

  /** Whether the server's text is the one this editor last saved or read. */
  private isHere({ draft, version }: Now): boolean {
    if (draft) return draft.id === this.id && draft.revision === this.revision;
    return !this.id && version === this.baseVersion;
  }

  /** Goes on from the server's text. A draft that is not live waits beside it. */
  private follow({ theirs, draft, version, old }: Now): void {
    const live = draft?.live ? draft : undefined;
    if (this.id && live?.id !== this.id) this.newId = madeUpId(this.random);
    this.base = theirs;
    this.waiting = old;
    this.id = live?.id;
    this.revision = live?.revision ?? 0;
    this.baseVersion = live?.base_version || version;
  }

  /** The text now: the note's draft when it holds more than the latest version, else that version. */
  private async readNow(): Promise<Now> {
    for (let tries = 0; ; tries++) {
      const view = await this.client.call("thread-view", { params: { id: this.canvas ?? "" } });
      const latest = latestOf(view);
      const { draft } = view;
      const now: Now = { theirs: withoutBorrowedTitle(latest.text, this.base), draft, version: latest.version, view };
      // Nothing to read when the draft is this editor's own, as it last saved it.
      if (!draft || (draft.live && !draft.dirty) || this.isHere(now)) return now;
      const d = await this.client.call("draft", { params: { id: draft.id } }).catch((e: unknown) => {
        if (tries < TRIES && isGone(e)) return undefined;
        throw e;
      });
      // Saved between the two answers, perhaps as a private draft: the two are never mixed, both are read again.
      if (d?.revision === draft.revision && !!d.live === !!draft.live) {
        const text = { title: d.title, body: d.body, files: d.files };
        if (draft.live) return { ...now, theirs: text };
        return { ...now, old: { id: d.id, revision: d.revision, updatedAt: d.updated_at, text } };
      }
      if (tries >= TRIES) throw new Error("This canvas is being changed right now. Try again in a moment.");
    }
  }
}

/** Who made a version of the note. */
function madeBy(view: ThreadView, version: number): MadeBy | undefined {
  return view.posts.find((p) => p.seq === version)?.made_by;
}
