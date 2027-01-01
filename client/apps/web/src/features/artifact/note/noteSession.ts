// One open note page's saving: what was typed goes to this browser's storage at once and to the server after a short
// pause, the server's other text comes into the editor around the caret, and leaving asks the server to keep a version.
// No React and no editor code in here: the page hands in how to read and change the editor.
import { PlainError } from "@cadenza/app-transport";
import {
  isGone,
  MEMBER_SAVE_AFTER_MS,
  NoteClosed,
  NoteHold,
  NoteWaits,
  sameText,
  SaveRetries,
  SlowSend,
  type DraftText,
  type NoteStrip,
} from "@cadenza/app-state";
import { NoteFiles } from "@cadenza/app-state/web";
import type { FileRef } from "@cadenza/app-transport/api";
import { forgottenMark, noteLeft } from "../../../app/keptNotes.ts";
import { KeptText } from "./keptText.ts";
import { DeletedElsewhere, isWriting, noteKey, tabLocks, type KeptNote } from "./noteSending.ts";
import type { NoteStart } from "./noteStart.ts";
import { heldFiles, type NotePaper, type NoteView } from "./noteView.ts";
import { keepTold } from "./toldHere.ts";
import type { GoneNote } from "./undoDelete.ts";

/** @internal Exported for its tests. */
export const SAVE_AFTER_MS = 800;
const STORE_AFTER_MS = 250;
const RETRY_FIRST_MS = 5_000;
const RETRY_MOST_MS = 60_000;

export class NoteSession {
  private chain: Promise<void> = Promise.resolve();
  private dirty: boolean;
  private busy = 0;
  private failed: unknown;
  private needsSave = false;
  private strip: NoteStrip | undefined;
  /** Every file this editor holds, also one whose place in the text was deleted: Undo can bring it back. */
  private files: FileRef[];
  private readonly going = new NoteFiles();
  private saveTimer: ReturnType<typeof setTimeout> | undefined;
  private storeTimer: ReturnType<typeof setTimeout> | undefined;
  private retryTimer: ReturnType<typeof setTimeout> | undefined;
  private retryAfter = RETRY_FIRST_MS;
  private readonly retries = new SaveRetries();
  private readonly slow = new SlowSend(() => this.closed || this.rest());
  /** This browser had every word when the send became slow, and nobody typed since. */
  private resting = false;
  private closed = false;
  /** A text is on its way, and the server hasn't said that it has it. */
  private sending = false;
  /** This browser has what the server doesn't. False when its storage is full or blocked. */
  private kept = true;
  /** News came that nothing has looked at yet. */
  private news = false;
  private readonly here: KeptText;
  /** Closed with its last text stored, which is from then on whoever's goes on from it. Without locks nothing else says so. */
  private handedOver = false;

  constructor(
    private readonly o: { scope: string; paper: NotePaper; show: (view: NoteView) => void; onSaved?: () => void },
    private readonly start: NoteStart,
  ) {
    this.files = start.text.files;
    this.here = new KeptText(start);
    this.going.of(this.files, start.text.body);
    this.strip = start.hold.told.notice;
    this.dirty = start.unsent;
    if (start.closed) {
      this.requireSave();
      // Explain the current role without sending anything or delaying access to the kept text.
      const warning = this.failed;
      void this.hold.checkAccess().catch((e: unknown) => {
        if (e instanceof NoteClosed && !this.closed && this.failed === warning) {
          this.failed = e;
          this.render();
        }
      });
    } else if (start.hold.old) o.paper.setReadOnly(true);
    this.render();
    if (this.dirty && !this.needsSave) void this.flush(true).catch(() => undefined);
  }

  get hold(): NoteHold {
    return this.start.hold;
  }

  /** The person typed. */
  changed(): void {
    if (this.closed) return;
    this.dirty = true;
    this.resting = false;
    this.render();
    this.storeTimer ??= setTimeout(() => this.store(), STORE_AFTER_MS);
    clearTimeout(this.saveTimer);
    const pause = this.retries.pause(this.hold.owner ? MEMBER_SAVE_AFTER_MS : SAVE_AFTER_MS, Date.now());
    this.saveTimer = setTimeout(() => void this.flush(true).catch(() => undefined), pause);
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

  private requireSave(error = new PlainError("Your text is still here to copy. Save to share it again.")): void {
    this.needsSave = true;
    this.failed = error;
    if (!this.closed) this.o.paper.setReadOnly(true);
  }

  /** Only an explicit Save may resume a refused edit. */
  saveRefused(): Promise<void> {
    return this.inTurn(async () => {
      if (!this.needsSave || !this.dirty || this.over) return;
      try {
        await this.hold.checkAccess();
      } catch (e) {
        this.failed = e;
        this.render();
        return;
      }
      this.needsSave = false;
      this.failed = undefined;
      this.o.paper.setReadOnly(false);
      await this.once(true);
    });
  }

  /** Saves now what is not saved. */
  flush(automatic = false): Promise<void> {
    clearTimeout(this.saveTimer);
    this.slow.begin();
    if (this.slow.on && !this.closed) this.rest();
    return this.inTurn(() =>
      this.slow.during(async () => {
        // A save ahead of this one may have been refused while this one waited.
        if (automatic && this.retries.pause(0, Date.now())) return;
        if (this.dirty) clearTimeout(this.retryTimer);
        await this.once(true);
      }),
    );
  }

  /** A send takes long: an open page says that the words are in this browser. A closed one kept them; the next may write there now. */
  private rest(): void {
    this.store();
    this.resting = this.kept && !this.over;
    this.render();
  }

  /** The server says the note changed: looks, and brings in what is new. sharing: who may write in it may have changed. */
  heard(sharing = false): void {
    if (this.closed) return;
    if (sharing && this.hold.owner) void this.inTurn(() => this.lookAccess());
    // The words wait for the owner, and this may be the version they waited for.
    if (this.dirty && isWriting(this.failed)) void this.flush(true).catch(() => undefined);
    // Something of mine waits, and its save soon meets the change. What is under way may have been answered before it.
    if ((this.dirty && !this.hold.owner) || this.news) return;
    this.news = true;
    void this.inTurn(() => (this.dirty ? this.meet() : this.once(false))).catch(() => undefined);
  }

  /** What is typed in somebody else's note goes out later than one's own: another version comes in around it meanwhile. */
  private async meet(): Promise<void> {
    this.news = false;
    if (this.needsSave || this.failed instanceof NoteClosed || this.over) return;
    try {
      const { text, strip } = await this.hold.refresh(this.current(), false);
      this.say(strip);
      await this.takeIn(text);
    } catch (e) {
      // Else the save meets it.
      if (e instanceof NoteClosed) this.requireSave(e);
    }
    this.store();
    this.render();
  }

  /** Whether somebody else's note still takes words from here: said at once, not when the next save is refused. */
  private async lookAccess(): Promise<void> {
    if (this.closed || this.over || this.needsSave) return;
    try {
      await this.hold.checkAccess();
    } catch (e) {
      // Not knowing changes nothing: the server decides about every save.
      if (!(e instanceof NoteClosed)) return;
      if (this.dirty) this.requireSave(e);
      else {
        this.failed = e;
        if (!this.closed) this.o.paper.setReadOnly(true);
      }
      this.store();
      return this.render();
    }
    if (!(this.failed instanceof NoteClosed)) return;
    this.failed = undefined;
    if (!this.closed) this.o.paper.setReadOnly(false);
    this.render();
  }

  /** Even a queued read can outlive the tab. Start the revision-bound keep now, but apply its answer in turn. */
  leave(reason?: "hide"): Promise<void> {
    this.store();
    const early = reason && (this.news || this.busy) && !this.dirty && !this.sending && !this.over && !this.hold.artifactId;
    const sent = early ? this.hold.keep(reason, this.chain) : undefined;
    void this.flush().catch(() => undefined);
    return this.inTurn(async () => {
      if (this.dirty || this.over) return;
      await (sent ?? this.hold.keep(reason));
      this.render();
    });
  }

  /**
   * Saves what was typed, throwing when that fails, and gives the text the server has, with the version that was made
   * of it here: before a version is put back.
   */
  async saved(): Promise<{ text: DraftText; version?: number }> {
    await this.flush();
    if (this.dirty) throw new PlainError("What you typed isn't saved yet.");
    await this.leave();
    return { text: this.current(), version: this.hold.ownVersion };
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

  /**
   * Deletes a note that has no version yet, and gives what it said, up to the last letter typed. Nothing once it has one.
   * When it can't be deleted, what was typed is saved as before.
   */
  async deleteNew(): Promise<GoneNote | undefined> {
    let gone: GoneNote | undefined;
    await this.inTurn(async () => {
      const { mark, owner } = this.start;
      const { draftId, newId } = this.hold.snapshot();
      if (!(await this.hold.deleteNew())) return this.render();
      // With what the editor doesn't show yet.
      const text = this.hold.sending(this.current()).unanswered ?? this.current();
      gone = { text, ids: [...new Set([draftId ?? newId, newId])], mark, owner };
      clearTimeout(this.saveTimer);
      clearTimeout(this.retryTimer);
      this.dirty = false;
      this.failed = undefined;
      this.settle();
    });
    return gone;
  }

  /** Throws away what this browser keeps of the text, when the note is closed to you. Gives how to keep it again. */
  throwAway(): () => void {
    clearTimeout(this.retryTimer);
    this.store();
    this.dirty = false;
    return this.here.take();
  }

  /** The person had the strip before them: it isn't said again. */
  seen(): void {
    keepTold(this.hold, this.strip && (this.strip.version ?? 0));
  }

  /** The one before was read, when somebody looks at the page. */
  private say(strip: NoteStrip | undefined): void {
    if (!strip || (strip.version && strip.version === this.strip?.version)) return;
    if (document.visibilityState !== "hidden" && !this.closed) this.seen();
    this.strip = strip;
  }

  hideStrip(): void {
    this.seen();
    this.strip = undefined;
    this.render();
  }

  /** Writes the unsaved text to this browser now. */
  store(): void {
    clearTimeout(this.storeTimer);
    this.storeTimer = undefined;
    if (this.over || this.handedOver || !(this.dirty || this.sending)) return;
    if (this.hold.owner && !this.needsSave && this.here.closedElsewhere()) {
      this.requireSave();
      this.render();
    }
    const text = this.current();
    const kept: KeptNote = { text, state: this.hold.snapshot(text), ...(this.needsSave && { closed: true }) };
    const { owner } = this.start;
    const { scope } = this.o;
    this.kept = this.here.keep({ scope, note: noteKey(kept.state), kept, at: Date.now(), ...(owner && { owner }) });
  }

  /** Signed out, or somebody else is signed in: what is typed here is not theirs to keep or to send. */
  private get over(): boolean {
    return forgottenMark(this.start.place) !== this.start.mark;
  }

  /** The page is gone. What is not saved stays in the browser, and is sent when the note or the app opens again. */
  close(): void {
    this.store();
    // A member save still has to record its outcome, even when leaving before the server answers.
    this.handedOver = !this.hold.owner && !tabLocks() && (this.dirty || this.sending) && this.kept;
    this.closed = true;
    for (const t of [this.saveTimer, this.storeTimer, this.retryTimer]) clearTimeout(t);
    void this.chain.finally(() => {
      this.start.release();
      // Nobody is left to try again here: the app does, while it is open.
      if (this.dirty) noteLeft();
    });
  }

  current(): DraftText {
    const text = this.o.paper.text();
    return { ...text, files: this.going.of(this.files, text.body) };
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
    if (this.needsSave || this.failed instanceof NoteClosed || this.hold.old || this.over || save !== this.dirty) return;
    const mine = this.current();
    const wasDirty = this.dirty;
    // Kept before it goes: only the server's answer says that it arrived.
    this.sending = wasDirty;
    this.store();
    if (this.needsSave) {
      this.sending = false;
      return;
    }
    if (wasDirty && this.hold.owner && !this.kept) {
      this.sending = false;
      this.failed = new PlainError("This browser is out of storage, so the note can't be saved.");
      this.retrySoon();
      this.render();
      throw this.failed;
    }
    this.dirty = false;
    this.busy++;
    this.render();
    try {
      const out = wasDirty ? await this.hold.save(mine) : await this.hold.refresh(mine);
      this.busy--;
      this.sending = false;
      this.say(out.strip);
      this.failed = undefined;
      this.retryAfter = RETRY_FIRST_MS;
      this.retries.over();
      await this.takeIn(out.text);
    } catch (e) {
      this.busy = Math.max(0, this.busy - 1);
      this.sending = false;
      this.dirty = this.dirty || wasDirty;
      if (e instanceof NoteWaits) {
        this.o.paper.setReadOnly(true);
        if (e.text) await this.takeIn(e.text);
        this.dirty = this.dirty || wasDirty;
      } else if (e instanceof NoteClosed) {
        if (this.dirty) this.requireSave(e);
        else this.failed = e;
      } else if (wasDirty) {
        this.failed = e;
        this.retrySoon(e);
      } else if (isGone(e)) this.failed = this.hold.owner ? new NoteClosed(this.hold.owner) : new DeletedElsewhere();
      else this.retrySoon(e);
      // After a refusal the words are for copying, not for a later retry if access returns.
      if (!wasDirty && !this.closed && this.failed instanceof NoteClosed) this.o.paper.setReadOnly(true);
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
      this.storeTimer = undefined;
      this.here.drop();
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
        this.files = heldFiles(this.files, next.files, from.files);
        return true;
      },
    });
    this.say(strip);
    if (!shown) {
      // Until it is in the editor, the note isn't saved as it looks here.
      this.dirty = true;
      this.failed ??= new PlainError("Couldn't show what changed elsewhere yet.");
      this.retrySoon();
      return;
    }
    if (!sameText(this.current(), target) && !this.dirty) this.changed();
  }

  private retrySoon(e?: unknown): void {
    clearTimeout(this.retryTimer);
    // A closed page's text waits in this browser. When it can't, this page's memory is all there is: it tries on.
    if (this.closed && this.kept) return;
    const delay = this.retries.failed(e, Date.now(), this.retryAfter);
    if (this.dirty && this.retries.pause(0, Date.now())) clearTimeout(this.saveTimer);
    this.retryTimer = setTimeout(() => {
      if (this.dirty) void this.flush(true).catch(() => undefined);
      else this.heard();
    }, delay);
    this.retryAfter = Math.min(this.retryAfter * 2, RETRY_MOST_MS);
  }

  private get status(): NoteView["status"] {
    if (this.failed && this.dirty) return "failed";
    if (this.hold.owner && this.dirty && !this.busy && this.kept) return "kept";
    if (this.dirty || this.busy) return this.slow.on && this.resting && this.kept ? "kept" : "saving";
    return "saved";
  }

  private render(): void {
    if (this.closed) return;
    this.o.show({
      status: this.status,
      strip: this.strip,
      old: this.hold.old,
      artifactId: this.hold.artifactId,
      draftId: this.hold.draftId,
      version: this.hold.version,
      files: this.files,
      error: this.failed,
      deleted: this.failed instanceof DeletedElsewhere,
      needsSave: this.needsSave,
    });
  }
}
