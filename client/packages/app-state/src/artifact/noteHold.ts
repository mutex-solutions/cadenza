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
// a draft is recognized by its text. Only a version that shows such a save arrived can move the merge base forward.
import type { Client } from "@cadenza/app-transport";
import type { Draft, DraftOutput } from "@cadenza/app-transport/api";
import { hasKind, isGone, madeUpId, mayHaveArrived, sameText, type DraftText } from "./draftTexts.ts";
import { canvasLeft, discardDraft, dropDraft, type Left } from "./discardDraft.ts";
import { fitted } from "./fileRoom.ts";
import { checkNoteAccess, nextSaveId, refusedNote, saveAsMember, type NoteOwner } from "./memberNote.ts";
import { both, NoteWaits, type Ahead, type Full, type Met, type NoteHoldState, type NoteSaved, type OldDraft } from "./noteHoldState.ts";
import { metDraft, metNote } from "./noteMeet.ts";
import { mergeNote } from "./noteMerge.ts";
import { atLimit, keepLiveDraft, saveLiveDraft, storedTries, trying, wasTried, withoutMarks, type Tries } from "./noteSave.ts";
import { findChange, findDraft, isAt, isUnkept, names, readNote, type NoteNow, type WaitingDraft } from "./noteRead.ts";
import { aheadOf, showAhead, withOwed, type NoteEditorText } from "./noteShow.ts";
import { NoteTold } from "./noteTold.ts";
import type { NoteStrip } from "./noteWords.ts";

const EMPTY: DraftText = { title: "", body: "", files: [] };

/** How often one save merges and tries again before it gives up for now. */
const TRIES = 6;

export class NoteHold {
  private id: string | undefined;
  private canvas: string | undefined;
  private newId: string;
  private revision = 0;
  private baseVersion = 0;
  private base: DraftText = EMPTY;
  startsOnlyYou: boolean | undefined; // Or by the access level. Not known for text an older app kept: the server then goes by the setting.
  private readonly member: NoteOwner | undefined;
  private waiting: WaitingDraft | undefined;
  private tries: Tries = {};
  private savedOn: number | undefined; // NoteHoldState has what it is.
  private ahead: Ahead | undefined;
  ownVersion: number | undefined; // The last version the server made of this editor's own text.
  told = new NoteTold();
  unseen = false; // Nobody looks at the note. Then no file is left out of a text that has too many: it waits to be opened.

  constructor(
    private readonly client: Client,
    at: { artifactId?: string; draftId?: string; onlyYou?: boolean; member?: NoteOwner } = {},
    private readonly random = (bytes: number): Uint8Array => globalThis.crypto.getRandomValues(new Uint8Array(bytes)),
  ) {
    this.canvas = at.artifactId;
    if (!this.canvas) this.told.know({ since: 0 });
    this.id = at.draftId;
    this.startsOnlyYou = at.onlyYou;
    this.member = at.member;
    this.newId = madeUpId(random);
  }

  /** Goes on from what snapshot gave, after the page or the app was closed. */
  static from(client: Client, state: NoteHoldState, random?: (bytes: number) => Uint8Array): NoteHold {
    const hold = new NoteHold(client, state, random);
    const { newId, revision, baseVersion, base, savedOn, ahead } = state;
    Object.assign(hold, { newId, revision, baseVersion, base, savedOn, ahead, told: new NoteTold(state) });
    hold.tries = { unanswered: state.unanswered, unansweredFirst: state.unansweredFirst, tried: state.tried };
    return hold;
  }

  /**
   * What to store beside the text. next: that text goes to the server now, so after a close in the middle it may be
   * there, and then it is this editor's own.
   */
  snapshot(next?: DraftText): NoteHoldState {
    return {
      artifactId: this.canvas,
      draftId: this.id,
      newId: this.newId,
      revision: this.revision,
      baseVersion: this.baseVersion,
      base: this.base,
      ...(this.savedOn !== undefined && { savedOn: this.savedOn }),
      ...storedTries(this.tries, next && this.full(next).text),
      ...(this.ahead && { ahead: this.ahead }),
      ...(this.startsOnlyYou !== undefined && { onlyYou: this.startsOnlyYou }),
      ...(this.member && { member: this.member }),
      ...this.told.snapshot(),
    };
  }

  /** The id a first save gives the note, before the server has it. */
  get ownId(): string {
    return this.newId;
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
    if (this.ahead && this.id && !this.tries.unanswered && sameText(full.text, this.base)) return this.refresh(mine);
    for (let tries = 0; ; tries++) {
      this.owe(mine, full);
      if (this.waiting) throw new NoteWaits(full.text);
      let met: Met | undefined;
      try {
        if (atLimit(this.tries)) {
          met = await this.meet(full.text);
          // The draft and version are unchanged, or no draft was made. The first save may still be on its way.
          if (!met) this.tries = withoutMarks(this.tries);
        }
        if (!met) {
          full = { ...full, text: await this.send(full.text) };
          return this.owe(mine, full);
        }
      } catch (e) {
        if (tries >= TRIES) throw e;
        let gone = isGone(e);
        if (hasKind(e, "conflict")) {
          try {
            met = await this.meet(full.text, (e as { artifactId?: string }).artifactId);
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
          if (!this.canvas) this.startsOnlyYou = true;
          continue;
        }
        if (!met) throw e;
      }
      full = this.fit(both(full, met));
      if (met.same && !this.waiting) return this.owe(mine, full);
    }
  }

  /**
   * Something changed on the server: brings it in, and writes only when mine holds more than it. When the server's
   * text is the one this editor last saved, mine comes back, unsent letters and all: save those first. send: false while
   * somebody else's note is written in: what is new comes in at once, and mine goes out after its pause.
   */
  async refresh(mine: DraftText, send = true): Promise<NoteSaved> {
    if (this.waiting) return { text: mine };
    let full = this.full(mine);
    if (send && this.ahead && (this.tries.unanswered || !sameText(full.text, this.base))) return this.save(mine);
    const d = !this.canvas && this.id ? await this.client.call("draft", { params: { id: this.id } }) : undefined;
    if (d?.artifact_id) this.canvas = d.artifact_id;
    let met: Met;
    if (this.canvas) {
      const now = await this.readNow();
      if (this.isHere(now)) {
        // The same text may be a version by now.
        this.keptAs(now.draft?.base_version || now.version);
        return this.owe(mine, full);
      }
      met = this.merge(full.text, now);
    } else if (d && d.revision !== this.revision) met = this.mergeDraft(full.text, d);
    else return this.owe(mine, full);
    full = this.fit(both(full, met));
    const out = this.owe(mine, full);
    if (this.waiting) throw new NoteWaits(full.text);
    return met.same || !send ? out : this.save(mine);
  }

  /**
   * Brings what this hold has and the editor doesn't into the editor. shown is false when the editor didn't take it:
   * the next save has it all the same, and show asks again. Store the text and snapshot after it.
   */
  async show(editor: NoteEditorText): Promise<{ shown: boolean; strip?: NoteStrip }> {
    const out = this.ahead ? await showAhead(editor, this.ahead) : { shown: true };
    if (out.shown) this.ahead = undefined;
    return { ...out, strip: this.told.say(out.strip) };
  }

  /** The text a save gave is what is kept from here on, where no editor is open. */
  shown(): void {
    this.ahead = undefined;
  }

  /** mine with what the editor doesn't show yet. */
  private full(mine: DraftText): Full {
    return this.fit(withOwed(mine, this.ahead));
  }
  private readonly fit = (full: Full): Full => (this.unseen ? full : fitted(full, this.base.files));

  /** The editor shows `mine`, and this hold goes on from the full text: the difference is kept until it is shown. */
  private owe(from: DraftText, { text, strip, other, unkept }: Full): NoteSaved {
    if (strip) this.told.clash(this.unseen ? strip : undefined);
    this.ahead = aheadOf(from, { text, strip, other, unkept });
    return { text, ...(strip && { strip }) };
  }

  /**
   * Whether an event of the server is about this note: by its canvas, or by its draft while it has none, also when the
   * save that made the draft got no answer yet. When an older app's Publish ends a draft, its event alone names the canvas.
   */
  isAbout(e: { thread?: string; ref?: string }): boolean {
    const mine = names(e, this.canvas, this.id ?? this.newId, !!this.member);
    if (mine) this.canvas ??= e.thread || undefined;
    return mine;
  }

  /** Asks the server to keep the text as a version now: on leaving. It never throws; the server keeps it later anyway. */
  async keep(reason?: "hide", after?: Promise<void>): Promise<void> {
    const { id, revision } = this;
    if (!id || this.waiting) return;
    // On tab exit only finish a first version for a draft this editor created and a revision it saved, not one it read.
    const first = reason === "hide" && !this.canvas;
    if (first && (this.id !== this.newId || this.savedOn !== 0)) return;
    const out = await keepLiveDraft(this.client, id, revision, first, this.told.writtenOn);
    if (after) await after;
    if (first && (this.canvas || this.id !== id || this.revision !== revision)) return;
    if (out?.artifact_id) this.canvas = out.artifact_id;
    if (out?.version) this.keptAs(out.version, true);
  }

  /** A new note starts Hidden and Only you, or not. Too late once its first save is on the way. */
  startOnlyYou(on: boolean): boolean {
    if (this.id || this.canvas || this.tries.unanswered) return false;
    this.startsOnlyYou = on;
    return true;
  }

  /** Deletes a note that has no version yet. False, and nothing is deleted, once it has one: that is the artifact's Delete. */
  async deleteNew(): Promise<boolean> {
    if (!this.canvas) await this.findUnanswered();
    if (this.canvas) return false;
    // The server may have made a version of it that nobody here heard of yet: that note stays.
    if (this.id) this.canvas = await dropDraft(this.client, this.id, this.revision);
    const gone = !this.canvas;
    this.startAnew(gone);
    return gone;
  }

  /** Deletes what this hold sent, and says what is left on the server. A text somebody else wrote there stays. */
  async takeBack(): Promise<Left> {
    if (this.canvas) return (await canvasLeft(this.readNow())).left;
    const there = await this.findUnanswered();
    if (there && (there.artifact_id || !wasTried(this.tries, there))) return "something";
    if (!this.id) return "unknown";
    const { left, canvas } = await discardDraft(this.client, this.id, this.revision);
    this.canvas = canvas;
    return left;
  }

  /** What to store before text is sent, for a later hold to know it as its own, beside those of earlier tries. */
  sending = (text: DraftText): NoteHoldState => ({ ...this.snapshot(), ...trying(this.tries, this.full(text).text) });

  /**
   * "Use this text": the earlier draft goes on as the note's text, with what was typed here since. When the note or the
   * draft changed since the person looked, nothing is saved: NoteWaits has the text to show, and the choice stays open.
   */
  async useOld(mine: DraftText = this.base): Promise<DraftText> {
    const old = this.waiting;
    if (!old) return this.full(mine).text;
    if (atLimit(this.tries)) {
      const now = await this.readNow();
      if (now.old?.id !== old.id || now.old.revision !== old.revision || now.version !== this.baseVersion)
        return this.changedChoice(now, mine, old);
      this.tries = withoutMarks(this.tries);
    }
    // No version holds the earlier draft's text either.
    const { text, strip } = this.fit(mergeNote(this.base, this.full(mine).text, old.text, true));
    const { tries } = this;
    this.tries = trying(tries, text);
    try {
      const out = await this.client.call("draft-save", {
        body: { id: old.id, ...text, revision: old.revision, base_version: this.baseVersion, live: true },
      });
      this.waiting = undefined;
      this.saved(out, text);
      this.owe(mine, { text, strip, unkept: true });
      return text;
    } catch (e) {
      if (!mayHaveArrived(e)) this.tries = tries;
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
    return this.changedChoice(await this.readNow(), mine, old);
  }

  private changedChoice(now: NoteNow, mine: DraftText, old: OldDraft): DraftText {
    const full = this.full(mine);
    // The same choice arrived before, without its answer.
    const arrived = !now.old && sameText(now.theirs, mergeNote(this.base, full.text, old.text, true).text);
    const met = arrived ? { ...full, text: now.theirs } : this.fit(both(full, this.merge(full.text, now)));
    if (arrived) this.follow(now);
    this.owe(mine, met);
    // Somebody else used or discarded the draft: nothing is left to choose.
    if (this.waiting) throw new NoteWaits(met.text, "This note changed while you chose. Check it, then choose again.");
    return met.text;
  }

  /** A first save without an answer may have made the note: then this is its draft, or its canvas. Gives what it reads. */
  private async findUnanswered(): Promise<Draft | undefined> {
    if (this.id || !this.tries.unanswered) return undefined;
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
    const { tries } = this;
    this.tries = trying(tries, text);
    const notArrived = (e: unknown) => {
      if (!mayHaveArrived(e)) this.tries = tries;
      throw e;
    };
    if (this.member) {
      const { canvas = "", baseVersion, newId, told } = this;
      this.keptAs(await saveAsMember(this.client, canvas, text, baseVersion, newId, told.writtenOn).catch(notArrived), true);
      this.newId = nextSaveId(this.newId, this.random);
      return this.confirmed(text);
    }
    const { out, saved } = await saveLiveDraft(this.client, this.snapshot(), text).catch(notArrived);
    return this.saved(out, saved);
  }

  private saved(out: DraftOutput, text: DraftText): DraftText {
    this.id = out.id;
    this.revision = out.revision;
    if (out.artifact_id) this.canvas = out.artifact_id;
    if (out.base_version) this.keptAs(out.base_version);
    return this.confirmed(text);
  }

  /** The version that has this editor's text now. Without sent, a new number says that the server kept what it had of it. */
  private keptAs(version: number, sent = false): void {
    if (sent) this.ownVersion = version;
    if (sent || version !== this.baseVersion) this.told.inVersion();
    this.baseVersion = version;
  }

  private confirmed(text: DraftText): DraftText {
    this.goOnFrom(text);
    this.savedOn = this.baseVersion;
    return text;
  }

  /** The next save starts a new draft: of the note, or of a new note when the note is gone too. */
  private startAnew(noteGone: boolean): void {
    if (noteGone) {
      this.tries = {};
      this.canvas = undefined;
      this.baseVersion = 0;
    }
    this.id = undefined;
    this.revision = 0;
    this.newId = madeUpId(this.random);
  }

  /** The server's text merged with mine, or nothing if the server hasn't changed. */
  private async meet(mine: DraftText, named?: string): Promise<Met | undefined> {
    if (named) this.canvas = named;
    const change = await findChange(this.client, this.snapshot());
    if (!change) return undefined;
    if (change.draftOnly) return this.mergeDraft(mine, change.draftOnly);
    this.canvas = change.canvas;
    const now = await this.readNow();
    return this.isHere(now) ? undefined : this.merge(mine, now, change.first);
  }

  /** Mine with the text now of a note without a version: nothing else holds that text. */
  private mergeDraft(mine: DraftText, d: Draft): Met {
    const theirs = { title: d.title, body: d.body, files: d.files };
    const met = metDraft(mine, theirs, this.snapshot());
    this.id = d.id;
    this.revision = d.revision;
    this.goOnFrom(theirs);
    return met;
  }

  /** Mine with the note's text now, which this hold goes on from. */
  private merge(mine: DraftText, now: NoteNow, first = false): Met {
    const met = metNote(mine, now, this.snapshot(), first);
    this.told.met(met);
    this.follow(now);
    return met;
  }

  /** Whether the server's text is the one this editor last saved or read. */
  private isHere = (now: NoteNow): boolean => isAt(now, this.id, this.revision, this.baseVersion);

  /**
   * The server's text is the base now. A save without an answer is in it, or is refused by its revision: a later text
   * that says the same is somebody else's.
   */
  private goOnFrom(theirs: DraftText): void {
    this.base = theirs;
    this.savedOn = undefined;
    this.tries = {};
  }

  /** Goes on from the server's text. A draft that is not live waits beside it. */
  private follow({ theirs, draft, version, old }: NoteNow): void {
    const live = draft?.live ? draft : undefined;
    if (this.member) this.newId = nextSaveId(this.newId, this.random);
    else if (this.id && live?.id !== this.id) this.newId = madeUpId(this.random);
    this.goOnFrom(theirs);
    this.waiting = old;
    this.id = live?.id;
    this.revision = live?.revision ?? 0;
    this.baseVersion = live?.base_version || version;
  }

  async checkAccess(): Promise<void> {
    if (this.member && this.canvas) await checkNoteAccess(this.client, this.canvas, this.member);
  }

  private async readNow(): Promise<NoteNow> {
    return this.told.read(await readNote(this.client, this.canvas ?? "", this.base, this.isHere, this.member), this.member);
  }
}
