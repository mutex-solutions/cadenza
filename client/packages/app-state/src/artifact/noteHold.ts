// One open editor's hold on a note that saves itself, on the web and the phone: reading it, saving what was typed, and
// going on when the server has another text by then. That text is merged by line and mine stay; nobody is asked.
// It keeps nothing on the device: snapshot says what to store beside the text.
//
// The rule that no word is lost by: a merge may take out only what a version holds or what this editor has shown. So
// the hold goes on from a text of the server (base) only together with `ahead`, what that text has and the editor
// doesn't show yet. Every save, read, retry and choice starts from the editor's text with `ahead` in it, and leaves the
// new difference there; it is stored beside the text, and ends only when the editor has it (show). Whether a version
// holds the other side's lines is asked of the very text that was read, never of an earlier one: where none does,
// both sides' lines stay, and that holds until the lines are shown. A save without an answer may be on the server, so
// a draft is recognized by its text. Only a version with this editor's receipt can move the merge base forward.
import type { Client } from "@cadenza/app-transport";
import type { Draft, DraftOutput } from "@cadenza/app-transport/api";
import { hasKind, isGone, madeUpId, mayHaveArrived, sameText, type DraftText } from "./draftTexts.ts";
import { canvasLeft, discardDraft, dropDraft, type Left } from "./discardDraft.ts";
import { arrivedSave, checkNoteAccess, refusedNote, saveAsMember, type NoteOwner } from "./memberNote.ts";
import { both, NoteWaits, type Ahead, type Full, type Met, type NoteHoldState, type NoteSaved, type OldDraft } from "./noteHoldState.ts";
import { mergeNote } from "./noteMerge.ts";
import { keepLiveDraft, saveLiveDraft } from "./noteSave.ts";
import { findDraft, isUnkept, readNote, stripOf, wereReplaced, type NoteNow, type WaitingDraft } from "./noteRead.ts";
import { showAhead, withAhead, type NoteEditorText } from "./noteShow.ts";
import { mergeStrip, type NoteStrip } from "./noteWords.ts";

const EMPTY: DraftText = { title: "", body: "", files: [] };

/** How often one save merges and tries again before it gives up for now. */
const TRIES = 6;

const CHOOSE_AGAIN = "This note changed while you chose. Check it, then choose again.";

export class NoteHold {
  private id: string | undefined;
  private canvas: string | undefined;
  private newId: string;
  private revision = 0;
  private baseVersion = 0;
  private base: DraftText = EMPTY;
  private onlyYou: boolean;
  private readonly member: NoteOwner | undefined;
  private waiting: WaitingDraft | undefined;
  private unanswered: DraftText | undefined;
  private unansweredFirst: DraftText | undefined;
  /** While the base is a text this editor saved and not one it read: the latest version then. */
  private savedOn: number | undefined;
  private ahead: Ahead | undefined;
  private own: number | undefined;

  constructor(
    private readonly client: Client,
    at: { artifactId?: string; draftId?: string; onlyYou?: boolean; member?: NoteOwner } = {},
    private readonly random = (bytes: number): Uint8Array => globalThis.crypto.getRandomValues(new Uint8Array(bytes)),
  ) {
    this.canvas = at.artifactId;
    this.id = at.draftId;
    this.onlyYou = !!at.onlyYou;
    this.member = at.member;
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
    hold.unansweredFirst = state.unansweredFirst;
    hold.ahead = state.ahead;
    return hold;
  }

  /**
   * What to store beside the text. next: that text goes to the server now, so after a close in the middle it may be
   * there, and then it is this editor's own.
   */
  snapshot(next?: DraftText): NoteHoldState {
    const { unansweredFirst } = this;
    const unanswered = this.unanswered ?? (next && this.full(next).text);
    return {
      artifactId: this.canvas,
      draftId: this.id,
      newId: this.newId,
      revision: this.revision,
      baseVersion: this.baseVersion,
      base: this.base,
      ...(unanswered && { unanswered }),
      ...(unansweredFirst && { unansweredFirst }),
      ...(this.ahead && { ahead: this.ahead }),
      ...(this.onlyYou && { onlyYou: true }),
      ...(this.member && { member: this.member }),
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

  /** Whose note it is, when it is somebody else's. */
  get owner(): NoteOwner | undefined {
    return this.member;
  }

  /** The version the text counts as made from. */
  get version(): number {
    return this.baseVersion;
  }

  /** The last version the server made of this editor's own text. */
  get ownVersion(): number | undefined {
    return this.own;
  }

  /** The earlier draft that waits for a choice, if any. */
  get old(): OldDraft | undefined {
    return this.waiting;
  }

  /** Whether the server has just this text. A choice may give another, which is still to be saved. */
  has(text: DraftText): boolean {
    return sameText(text, this.base);
  }

  /** Reads the note: the text now, or an empty page for a new one. mine: the text the editor's was made from, when it shows one already. */
  async open(mine?: DraftText): Promise<{ text: DraftText; version: number; old?: OldDraft }> {
    // Read before, and not all of it is shown: that stays owed, and refresh looks for news.
    if (this.ahead) return { text: this.base, version: this.baseVersion, old: this.waiting };
    let unkept = true;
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
    if (this.canvas) {
      const now = await this.readNow();
      unkept = isUnkept(now);
      // Its own draft isn't read again.
      if (!this.isHere(now)) this.follow(now);
    }
    if (mine) this.owe(mine, { text: this.base, unkept });
    return { text: this.base, version: this.baseVersion, old: this.waiting };
  }

  /** Saves mine. Refused because the server has another text, it merges and saves again. */
  async save(mine: DraftText): Promise<NoteSaved> {
    if (this.waiting) throw new NoteWaits();
    let full = this.full(mine);
    // Nothing to write: the server has it all, only the editor doesn't. There may be news since.
    if (this.ahead && this.id && !this.unanswered && sameText(full.text, this.base)) return this.refresh(mine);
    for (let tries = 0; ; tries++) {
      this.owe(mine, full);
      if (this.waiting) throw new NoteWaits(full.text);
      try {
        full = { ...full, text: await this.send(full.text) };
        return this.owe(mine, full);
      } catch (e) {
        if (tries >= TRIES) throw e;
        let met: Met | undefined;
        let gone = isGone(e);
        if (hasKind(e, "conflict")) {
          try {
            met = await this.meet(full.text, e);
          } catch (why) {
            // Deleted since, or the canvas this draft became was.
            gone = isGone(why);
            if (!gone) throw why;
          }
        }
        if (gone && this.member) return refusedNote(this.client, this.canvas ?? "", this.member);
        if (gone && (this.id || this.canvas)) {
          this.startAnew(!this.id);
          // Who could read the note that is gone isn't known any more: what goes on is for the person only.
          if (!this.canvas) this.onlyYou = true;
          continue;
        }
        if (!met) throw e;
        full = both(full, met);
        if (!met.same || this.waiting) continue;
        return this.owe(mine, full);
      }
    }
  }

  /**
   * Something changed on the server: brings it in, and writes only when mine holds more than it. When the server's
   * text is the one this editor last saved, mine comes back, unsent letters and all: save those first.
   */
  async refresh(mine: DraftText): Promise<NoteSaved> {
    if (this.waiting) return { text: mine };
    let full = this.full(mine);
    if (this.ahead && (this.unanswered || !sameText(full.text, this.base))) return this.save(mine);
    const d = !this.canvas && this.id ? await this.client.call("draft", { params: { id: this.id } }) : undefined;
    if (d?.artifact_id) this.canvas = d.artifact_id;
    let met: Met;
    if (this.canvas) {
      const now = await this.readNow();
      if (this.isHere(now)) {
        // The same text may be a version by now.
        this.baseVersion = now.draft?.base_version || now.version;
        return this.owe(mine, full);
      }
      met = this.merge(full.text, now);
    } else if (d && d.revision !== this.revision) met = this.mergeDraft(full.text, d);
    else return this.owe(mine, full);
    full = both(full, met);
    const out = this.owe(mine, full);
    if (this.waiting) throw new NoteWaits(full.text);
    return met.same ? out : this.save(mine);
  }

  /**
   * Brings what this hold has and the editor doesn't into the editor. shown is false when the editor didn't take it:
   * the next save has it all the same, and show asks again. Store the text and snapshot after it.
   */
  async show(editor: NoteEditorText): Promise<{ shown: boolean; strip?: NoteStrip }> {
    if (!this.ahead) return { shown: true };
    const out = await showAhead(editor, this.ahead);
    if (out.shown) this.ahead = undefined;
    return out;
  }

  /** The text a save gave is what is kept from here on, where no editor is open. */
  shown(): void {
    this.ahead = undefined;
  }

  /** mine with what the editor doesn't show yet. */
  private full(mine: DraftText): Full {
    const { ahead } = this;
    return ahead ? { ...withAhead(mine, ahead), other: ahead.other, unkept: ahead.unkept } : { text: mine };
  }

  /** The editor shows `mine`, and this hold goes on from the full text: the difference is kept until it is shown. */
  private owe(from: DraftText, { text, strip, other, unkept }: Full): NoteSaved {
    if (sameText(from, text)) this.ahead = undefined;
    else this.ahead = { from, text, ...(strip && { strip }), ...(other && { other }), ...(unkept && { unkept }) };
    return { text, ...(strip && { strip }) };
  }

  /** The saves without an answer once `text` goes out too. */
  private trying(text: DraftText): Pick<NoteHoldState, "unanswered" | "unansweredFirst"> {
    const { unanswered: last } = this;
    return { unanswered: text, unansweredFirst: this.unansweredFirst ?? (last && !sameText(last, text) ? last : undefined) };
  }

  /** Whether a text of the server is an earlier save of this editor that got no answer. */
  private isOwn(theirs: DraftText): boolean {
    return [this.unanswered, this.unansweredFirst].some((t) => t && sameText(t, theirs));
  }

  /**
   * Whether an event of the server is about this note: by its canvas, or by its draft while it has none, also when the
   * save that made the draft got no answer yet. When an older app's Publish ends a draft, its event alone names the canvas.
   */
  isAbout(e: { thread?: string; ref?: string }): boolean {
    if (this.canvas) return e.thread === this.canvas || (!!this.member && e.ref === this.canvas);
    const mine = !!e.ref && e.ref === (this.id ?? this.newId);
    if (mine) this.canvas = e.thread || undefined;
    return mine;
  }

  /** Asks the server to keep the text as a version now: on leaving. It never throws; the server keeps it later anyway. */
  async keep(): Promise<void> {
    if (!this.id || this.waiting) return;
    const out = await keepLiveDraft(this.client, this.id, this.revision);
    if (out?.artifact_id) this.canvas = out.artifact_id;
    if (out?.version) this.own = this.baseVersion = out.version;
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
    if (this.id) await dropDraft(this.client, this.id, this.revision);
    this.startAnew(true);
    return true;
  }

  /** Deletes what this hold sent, and says what is left on the server. A text somebody else wrote there stays. */
  async takeBack(): Promise<Left> {
    if (this.canvas) return (await canvasLeft(this.readNow())).left;
    const there = await this.findUnanswered();
    if (there && (there.artifact_id || !this.isOwn(there))) return "something";
    if (!this.id) return "unknown";
    const { left, canvas } = await discardDraft(this.client, this.id, this.revision);
    this.canvas = canvas;
    return left;
  }

  /** What to store before text is sent, for a later hold to know it as its own, beside those of earlier tries. */
  sending = (text: DraftText): NoteHoldState => ({ ...this.snapshot(), ...this.trying(this.full(text).text) });

  /**
   * "Use this text": the earlier draft goes on as the note's text, with what was typed here since. When the note or the
   * draft changed since the person looked, nothing is saved: NoteWaits has the text to show, and the choice stays open.
   */
  async useOld(mine: DraftText = this.base): Promise<DraftText> {
    const old = this.waiting;
    if (!old) return this.full(mine).text;
    // No version holds the earlier draft's text either.
    const { text } = mergeNote(this.base, this.full(mine).text, old.text, true);
    const { unanswered, unansweredFirst } = this;
    Object.assign(this, this.trying(text));
    try {
      const out = await this.client.call("draft-save", {
        body: { id: old.id, ...text, revision: old.revision, base_version: this.baseVersion, live: true },
      });
      this.waiting = undefined;
      this.saved(out, text);
      this.owe(mine, { text, unkept: true });
      return text;
    } catch (e) {
      if (!mayHaveArrived(e)) Object.assign(this, { unanswered, unansweredFirst });
      return this.chooseAgain(e, mine, old);
    }
  }

  /** "Discard": the earlier draft goes; one already gone counts as discarded. Gives the text to go on with. */
  async discardOld(mine: DraftText = this.base): Promise<DraftText> {
    const old = this.waiting;
    if (old) {
      try {
        await this.client.call("draft-discard", { params: { id: old.id }, query: { revision: old.revision } });
      } catch (e) {
        if (!isGone(e)) return this.chooseAgain(e, mine, old);
      }
      this.waiting = undefined;
      this.startAnew(false);
    }
    return this.full(mine).text;
  }

  /** A choice was refused because something changed since it was offered: the note is read again, and mine kept. Saves nothing. */
  private async chooseAgain(e: unknown, mine: DraftText, old: OldDraft): Promise<DraftText> {
    if (!hasKind(e, "conflict") && !isGone(e)) throw e;
    const now = await this.readNow();
    const full = this.full(mine);
    // The same choice arrived before, without its answer.
    const arrived = !now.old && sameText(now.theirs, mergeNote(this.base, full.text, old.text, true).text);
    const met = arrived ? { ...full, text: now.theirs } : both(full, this.merge(full.text, now));
    if (arrived) this.follow(now);
    this.owe(mine, met);
    // Somebody else used or discarded the draft: nothing is left to choose.
    if (this.waiting) throw new NoteWaits(met.text, CHOOSE_AGAIN);
    return met.text;
  }

  /** A first save without an answer may have made the note: then this is its draft, or its canvas. Gives what it reads. */
  private async findUnanswered(): Promise<Draft | undefined> {
    if (this.id || !this.unanswered) return undefined;
    const d = await findDraft(this.client, this.newId);
    if (!d) return undefined;
    this.id = d.id;
    this.revision = d.revision;
    if (d.artifact_id) this.canvas = d.artifact_id;
    return d;
  }

  /** Sends text and gives it back as the server has it: under its new name when the note was renamed elsewhere. */
  private async send(text: DraftText): Promise<DraftText> {
    // Set before the answer: whoever stores the state meanwhile knows that this text may be on the server.
    const { unanswered, unansweredFirst } = this;
    Object.assign(this, this.trying(text));
    const notArrived = (e: unknown) => {
      if (!mayHaveArrived(e)) Object.assign(this, { unanswered, unansweredFirst });
      throw e;
    };
    if (this.member) {
      this.baseVersion = await saveAsMember(this.client, this.canvas ?? "", text, this.baseVersion, this.newId).catch(notArrived);
      this.own = this.baseVersion;
      this.newId = madeUpId(this.random);
      return this.confirmed(text);
    }
    const { out, saved } = await saveLiveDraft(this.client, this.snapshot(), text).catch(notArrived);
    return this.saved(out, saved);
  }

  private saved(out: DraftOutput, text: DraftText): DraftText {
    this.id = out.id;
    this.revision = out.revision;
    if (out.artifact_id) this.canvas = out.artifact_id;
    if (out.base_version) this.baseVersion = out.base_version;
    return this.confirmed(text);
  }

  private confirmed(text: DraftText): DraftText {
    this.unanswered = undefined;
    this.unansweredFirst = undefined;
    this.savedOn = this.baseVersion;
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
  private async meet(mine: DraftText, e: unknown): Promise<Met | undefined> {
    const named = (e as { artifactId?: string }).artifactId;
    if (named) this.canvas = named;
    if (this.canvas) {
      const now = await this.readNow();
      if (this.isHere(now)) return undefined;
      return this.merge(mine, now);
    }
    // A new note: an earlier try of this save arrived, or the same draft is open elsewhere.
    const d = await findDraft(this.client, this.id ?? this.newId);
    if (!d || (this.id && d.revision === this.revision)) return undefined;
    if (d.artifact_id) {
      // It is a note with versions by now, and is read as one: an older app's private text may be in the draft. Under an
      // id only this editor has, somebody went on from a try of its own, and nobody knows which: all of theirs stays.
      const first = !this.id;
      this.canvas = d.artifact_id;
      const now = await this.readNow();
      return this.merge(mine, now, first || isUnkept(now));
    }
    return this.mergeDraft(mine, d);
  }

  /** Mine with the text now of a note without a version: nothing else holds that text. */
  private mergeDraft(mine: DraftText, d: Draft): Met {
    const theirs = { title: d.title, body: d.body, files: d.files };
    const { text, clashes } = mergeNote(this.isOwn(theirs) ? theirs : this.base, mine, theirs, true);
    this.id = d.id;
    this.revision = d.revision;
    this.goOnFrom(theirs);
    return { text, same: sameText(text, theirs), strip: clashes ? mergeStrip(undefined, 0) : undefined, unkept: true };
  }

  /** Mine with the note's text now. Where both changed a line, theirs stays too when no version holds it. */
  private merge(mine: DraftText, now: NoteNow, unkept = isUnkept(now)): Met {
    const { theirs, version, view } = now;
    const arrived = this.member && arrivedSave(view, this.baseVersion, this.newId);
    const { text, clashes } = mergeNote(arrived ?? (this.isOwn(theirs) ? theirs : this.base), mine, theirs, unkept);
    const replaced = this.savedOn !== undefined && wereReplaced(now, this.base, this.savedOn, text);
    const other = unkept ? undefined : stripOf(view, version, this.baseVersion, this.base, this.member);
    this.follow(now);
    const strip = replaced ? mergeStrip(undefined, version) : clashes ? (other ?? mergeStrip(undefined, 0)) : undefined;
    return { text, same: sameText(text, theirs), strip, other, unkept };
  }

  /** Whether the server's text is the one this editor last saved or read. */
  private isHere({ draft, version }: NoteNow): boolean {
    if (draft) return draft.id === this.id && draft.revision === this.revision;
    return !this.id && version === this.baseVersion;
  }

  /**
   * The server's text is the base now. A save without an answer is in it, or is refused by its revision: a later text
   * that says the same is somebody else's.
   */
  private goOnFrom(theirs: DraftText): void {
    this.base = theirs;
    this.savedOn = undefined;
    this.unanswered = undefined;
    this.unansweredFirst = undefined;
  }

  /** Goes on from the server's text. A draft that is not live waits beside it. */
  private follow({ theirs, draft, version, old }: NoteNow): void {
    const live = draft?.live ? draft : undefined;
    if (this.member || (this.id && live?.id !== this.id)) this.newId = madeUpId(this.random);
    this.goOnFrom(theirs);
    this.waiting = old;
    this.id = live?.id;
    this.revision = live?.revision ?? 0;
    this.baseVersion = live?.base_version || version;
  }

  async checkAccess(): Promise<void> {
    if (this.member && this.canvas) await checkNoteAccess(this.client, this.canvas, this.member);
  }

  private readNow(): Promise<NoteNow> {
    return readNote(this.client, this.canvas ?? "", this.base, (n) => this.isHere(n), this.member);
  }
}
