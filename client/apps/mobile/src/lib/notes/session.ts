// One open note on the phone. What is typed goes into a file on the phone first, then to the note's source when the
// source can be reached. Another text that arrives meanwhile is brought into the editor around what is being typed.
// A note that lives on this phone only has no source: it ends at the file. The file never waits for the source.
import { MEMBER_SAVE_AFTER_MS, showAhead, SlowSend, type DraftText, type NoteEditorText, type NoteSaved } from "@cadenza/app-state";
import { keepVersion } from "./localVersions";
import { fileFrom } from "./noteFile";
import { sameNote } from "./sameNote";
import { SendAgain } from "./sendAgain";
import { afterApply, CLOSED, DELETED, EMPTY, isEmpty, NOT_WRITTEN, restsAt, stateOf, within } from "./sessionText";
import type { NoteLink, SessionDeps, SessionState } from "./sessionState";
import type { Claim } from "./store";
import { Timer } from "./timer";
import { LOOK_AGAIN_MS, NOTE_IDLE_MS, NOTE_PAUSE_MS, SAFE_WAIT_MS, SHOW_AGAIN_MS } from "./timing";

export class NoteSession {
  state: SessionState = { loaded: false, text: EMPTY, status: "saved", version: 0 };
  private readonly claim: Claim;
  private hasFile: boolean;
  /** The text the server last confirmed: what is typed differs from it until it is sent. */
  private confirmed: DraftText | undefined;
  private readonly pause: Timer;
  /** The first edit sets the disk deadline. Later edits postpone only the send. */
  private readonly filing: Timer;
  /** Keeps a version of a phone-only note, or reads one of a source again. */
  private readonly idle: Timer;
  private closed = false;
  private moved = false;
  private deleted = false; // Gone from the source, and nothing typed since.
  private news = false; // A source change still to read.
  /** A save failed because the source was away: the next sign of it sends again. */
  private waiting = false;
  private readonly again: SendAgain;
  private readonly slow: SlowSend;
  private filed: DraftText | undefined; // The last text written.
  private writing = 0; // A write still under way can replace a text restored by Undo.
  private refusal: string | undefined; // Why the phone has no copy of what is on the screen.

  constructor(private readonly d: SessionDeps) {
    this.claim = d.store.claim(d.key);
    [this.pause, this.filing, this.idle] = [new Timer(d), new Timer(d), new Timer(d)];
    this.again = new SendAgain(d, () => this.retry(true));
    this.slow = new SlowSend(() => this.rest(), d);
    this.hasFile = !!d.record;
    this.filed = d.record?.text;
    // Left without a copy, and opened again before the app was closed: memory has the words, the phone does not.
    if (d.store.unwritten(d.key)) this.refusal = NOT_WRITTEN;
  }

  /** A note of this phone only has no agents. */
  get startsOnlyYou(): boolean {
    return this.d.link?.startsOnlyYou ?? true;
  }

  private get local(): boolean {
    return !this.d.link;
  }

  /** The source has not confirmed what is in the editor. */
  private get dirty(): boolean {
    return !this.confirmed || !sameNote(this.confirmed, this.state.text);
  }

  private here(error?: string, text = this.state.text): Pick<SessionState, "status" | "error"> {
    return restsAt(text, this.filed, this.refusal, error);
  }

  private rest(): void {
    if (this.slow.on && !this.writing && this.state.status === "saving") this.set({ status: this.here().status });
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
      this.set({ ...stateOf(record, this.d.link?.owner), ...((this.local || record.unsent) && this.here(undefined, record.text)) });
    } else if (this.local) {
      this.set({ loaded: true, status: "onPhone" });
    }
    if (this.local) return Promise.resolve();
    this.news = !!record && !!this.d.resumed;
    // A file with text the source never confirmed is sent: only reading would leave it on the phone.
    return this.request(async () => {
      // The outbox can finish between reading the file and this page getting its turn.
      if (record?.unsent && this.d.link?.owner) {
        const closed = (await this.d.store.get(record.key))?.closed;
        if (closed) this.set({ closed });
      }
      return this.news ? this.look() : this.read();
    });
  }

  private async read(): Promise<void> {
    const link = this.d.link;
    if (!link) return;
    try {
      const got = await link.open(this.state.loaded ? (this.confirmed ?? EMPTY) : undefined);
      this.again.over();
      this.confirmed = got.text;
      if (!this.state.loaded) this.set({ loaded: true, text: got.text, owner: link.owner });
      await this.show(link);
      const { artifactId, version, owner } = link;
      this.set({ status: "saved", error: undefined, old: got.old, artifactId, version, owner, closed: undefined });
      if (this.news) await this.look();
    } catch (e) {
      if (this.state.loaded && this.d.closed?.(e)) return this.shut(e);
      // Without the source and without a file there is nothing to show, and nothing is typed into an empty page.
      if (this.state.loaded && this.d.away(e)) this.set(this.here());
      else this.set({ status: "failed", error: this.d.errorText(e) });
      if (!this.state.loaded && this.d.away(e)) this.tryAgain(e);
    }
  }

  private tryAgain(e: unknown): void {
    this.again.after(e, !this.closed);
    if (this.again.pause()) this.stopPause(false);
  }

  /** The editor's text changed. */
  typed(text: DraftText): void {
    if (!this.state.loaded || this.closed || this.state.closed || this.state.old) return;
    if (sameNote(text, this.state.text)) return;
    // Not saved stays until one copy worked: another letter saves nothing.
    const stuck = this.refusal !== undefined && this.state.status === "failed";
    this.set(stuck ? { text } : { text, status: "saving", error: undefined });
    // Each save of somebody else's note is a version others see, so it waits longer; the phone has the text all the same.
    const theirs = !!this.d.link?.owner;
    const pause = this.again.pause(theirs ? MEMBER_SAVE_AFTER_MS : NOTE_PAUSE_MS);
    this.pause.set(() => void this.flush(true).catch(() => undefined), pause);
    this.filing.once(() => void this.write().catch(() => undefined), theirs ? NOTE_PAUSE_MS : 1000);
    if (this.local) this.idle.set(() => void this.keepLocal(), NOTE_IDLE_MS);
  }

  /** Writes what is typed to the phone now and sends it. Resolves when the file is written; rejects when it can't be. */
  flush(automatic = false): Promise<void> {
    this.stopPause();
    const wrote = this.write();
    if (this.local) return wrote;
    this.slow.begin();
    this.later(() => this.slow.during(() => wrote.catch(() => undefined).then(() => this.send(automatic))));
    return wrote;
  }

  /** The source can be reached again, or the person asks to try again. */
  retry(automatic = false): void {
    if (this.closed) return;
    const { loaded, status } = this.state;
    // By its turn an earlier read may have shown the note, and somebody types in it.
    if (!loaded) this.later(() => (this.state.loaded ? this.look() : this.read()));
    // In somebody else's note the end of the pause sends what is being typed.
    else if (this.d.link?.owner && this.pause.on) return;
    else if (this.waiting || status === "failed") void this.flush(automatic).catch(() => undefined);
  }

  /** Whether an event of the source is about this note. */
  isAbout(e: { thread?: string; ref?: string }): boolean {
    return !!this.d.link?.isAbout(e);
  }

  /** Something changed on the source: another device, or an agent's version. */
  changed(): void {
    if (this.closed || this.local || this.state.closed || this.state.old) return;
    this.news = true;
    if (!this.state.loaded) return;
    this.later(() => this.look());
  }

  /**
   * Reads what is new. What is typed and not sent goes first: its save meets the change, a read would call it sent.
   * While somebody types, the end of the pause does either; that is long in somebody else's note, so it comes in before.
   */
  private async look(explicit = false): Promise<void> {
    if (this.d.link?.owner && this.d.link.checkAccess) {
      try {
        await this.d.link.checkAccess();
        if (this.state.closed) {
          if (!explicit) return this.set({ error: "Your text is still here to copy. Save to share it again." });
          this.set({ closed: undefined, error: undefined });
        }
      } catch (e) {
        if (this.d.closed?.(e)) return this.shut(e);
        if (this.state.closed) return this.set({ error: this.d.errorText(e) });
        // A transient lookup failure is not a revocation. The server also checks every read and save.
      }
    }
    if (!this.pause.on || !this.dirty) await this.send();
    else if (this.d.link?.owner) await this.meet(this.d.link);
  }

  /** Another version comes in around what is being typed, and nothing goes out. */
  private async meet(link: NoteLink): Promise<void> {
    this.news = false;
    this.confirmed = undefined; // An earlier text is one to send from here on, too.
    try {
      await this.show(link, (await link.refresh(this.state.text, false)).strip);
    } catch (e) {
      if (this.d.closed?.(e)) return this.shut(e); // Else the save meets it.
    }
    await this.write().catch(() => undefined);
    this.set({ version: link.version });
  }

  /** Opening a refused note is for review. Only Save asks to resume sending. */
  saveRefused(): void {
    this.later(async () => {
      if (this.state.closed) await this.look(true);
    });
  }

  /** The app goes to the background, or Vim's :w: the file is written now, and the text is kept as a version. */
  async keep(): Promise<void> {
    await this.flush().catch(() => undefined);
    if (this.local) return this.keepLocal();
    this.later(() => this.keepOnSource());
  }

  /** The text is kept as a version now, and this resolves once the source answered or could not be asked. */
  async keepNow(): Promise<void> {
    await this.flush().catch(() => undefined);
    if (!this.local) await this.request(() => this.keepOnSource()).catch(() => undefined);
  }

  /**
   * The person leaves the note. Resolves once the text is on the phone; sending goes on after that. Rejects when the
   * file could not be written: the text is then only in the editor.
   */
  async leave(): Promise<void> {
    if (this.moved) return;
    this.seen();
    this.idle.stop();
    await this.flush();
    this.closed = true;
    this.again.over();
    if (this.local) await this.keepLocal();
    else this.later(() => this.keepOnSource());
  }

  /**
   * Before the person leaves: nothing when everything typed is on the phone, else whether it is safe there or on the
   * source, once that is known. A phone or a source that doesn't answer is not waited for.
   */
  safe(): Promise<boolean> | undefined {
    if (this.closed || (!this.pause.on && !this.filing.on && this.refusal === undefined)) return undefined;
    const kept = this.flush().then(
      () => true,
      // It is on its way to the source all the same.
      () => this.request(() => Promise.resolve()).then(() => !this.local && !this.dirty),
    );
    return within(kept, SAFE_WAIT_MS, this.d);
  }

  /** The note's file went elsewhere (it was moved): nothing more is written here, also not on leaving. */
  gone(): void {
    this.stopPause();
    this.idle.stop();
    this.again.over();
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

  /** The person had the strip before them, also one that another takes the place of: it isn't said again. */
  seen(): void {
    if (!this.closed) this.d.link?.seen?.(this.state.strip && (this.state.strip.version ?? 0));
  }

  dismissStrip(): void {
    this.seen();
    this.set({ strip: undefined });
  }

  private stopPause(stopFiling = true): void {
    this.pause.stop();
    if (stopFiling) this.filing.stop();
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
    this.writing++;
    let held: boolean;
    let text = this.state.text;
    try {
      held = await this.d.store.write(this.claim, (kept) => {
        text = this.state.text;
        return fileFrom(kept, text, this.d, { unsent: this.dirty, closed: this.state.closed });
      });
    } catch (e) {
      this.refusal = this.d.errorText(e);
      this.set({ status: "failed", error: this.refusal });
      throw e;
    } finally {
      this.writing--;
    }
    const again = this.refusal !== undefined;
    this.refusal = undefined;
    if (!held) return this.set({ status: "failed", error: CLOSED });
    this.hasFile = true;
    this.filed = text;
    const waits = !!this.d.link?.owner && this.pause.on;
    // Lines of somebody else that came in tell of themselves as typing does, and the source has them.
    const rests = waits && !this.dirty ? "saved" : "onPhone";
    if (this.local || waits) this.set({ status: sameNote(this.state.text, text) ? rests : "saving", error: undefined });
    else if (again && this.dirty) this.set(this.state.closed ? { status: this.here().status } : this.here());
    else this.rest();
  }

  private send(automatic = true): Promise<void> {
    if (automatic && this.again.pause()) return Promise.resolve();
    if (!this.state.loaded || this.state.old || this.state.closed) return Promise.resolve();
    if (this.news && !this.dirty) return this.exchange("refresh");
    if (this.nothingYet) return Promise.resolve();
    if (this.dirty) return this.exchange("save");
    this.set({ status: "saved" });
    return Promise.resolve();
  }

  /** Written before it goes out as a version others see: after a close in the middle the source knows it again by this. */
  private async noted(): Promise<boolean> {
    try {
      await this.write();
      return this.d.store.holds(this.claim);
    } catch {
      return false;
    }
  }

  /** Saves or reads, and brings what the server has into the editor and the file. */
  private async exchange(how: "save" | "refresh"): Promise<void> {
    const link = this.d.link;
    if (!link) return;
    this.news = false;
    // From here on the source may have this text: going back to the one before is a change to send too.
    if (how === "save") this.confirmed = undefined;
    let out: NoteSaved;
    const mine = this.state.text;
    if (how === "save" && link.owner && !(await this.noted())) return;
    try {
      out = await link[how](mine);
    } catch (e) {
      return this.refused(link, how, e);
    }
    this.waiting = false;
    this.again.over();
    this.deleted = false;
    if (this.state.closed) this.set({ closed: undefined });
    this.confirmed = out.text;
    await this.show(link, out.strip);
    await this.settle(link);
  }

  private async refused(link: NoteLink, how: "save" | "refresh", e: unknown): Promise<void> {
    if (this.d.closed?.(e)) return this.shut(e);
    const waits = this.d.waits?.(e);
    if (waits) {
      // An older app saved a private draft meanwhile. The person chooses; what was typed stays in the editor and here.
      this.confirmed = how === "save" ? undefined : (waits.text ?? this.state.text);
      await this.show(link);
      await this.settle(link);
      return this.set({ old: link.old, ...(this.dirty && this.here()) });
    }
    const writing = !!this.d.writing?.(e);
    this.waiting = writing || this.d.away(e);
    if (how === "save") {
      const error = writing ? this.d.errorText(e) : undefined;
      this.set(this.waiting ? this.here(error) : { status: this.d.tooLong?.(e) ? "tooLong" : "failed", error: this.d.errorText(e) });
      if (this.waiting) this.tryAgain(e);
    } else if (this.d.deleted?.(e)) {
      this.deleted = true;
      this.hasFile = false;
      if (!this.dirty) await this.d.store.removeClaimed(this.claim).catch(() => undefined);
      this.set({ error: DELETED, artifactId: undefined });
    } else {
      // Any other read that failed changes nothing about what is saved.
      this.idle.set(() => this.changed(), LOOK_AGAIN_MS);
    }
  }

  /** Its owner no longer shares the note. What was not sent stays here, to copy; the rest is not kept. */
  private async shut(e: unknown): Promise<void> {
    this.waiting = false;
    this.deleted = true;
    this.stopPause();
    this.again.over();
    this.set({ closed: this.d.closed?.(e), ...(this.dirty ? this.here() : { status: "saved" }), error: this.d.errorText(e) });
    if (this.dirty) {
      return this.write().then(
        () => this.set({ status: this.here().status }),
        () => undefined,
      );
    }
    this.hasFile = false;
    await this.d.store.removeClaimed(this.claim).catch(() => undefined);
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
      if (took) this.state = { ...this.state, text: afterApply(this.state.text, next, from, this.d.merge) };
      return took;
    },
  };

  /** Brings what the link has and the editor doesn't into the editor. What isn't taken now is offered again soon. */
  private async show(link: NoteLink, said?: NoteSaved["strip"]): Promise<void> {
    const { shown, strip = said } = await link.show(this.editor);
    if (strip && (!this.state.strip || strip.version !== this.state.strip.version)) {
      this.seen();
      this.set({ strip });
    }
    if (shown || this.closed) return;
    this.idle.set(() => this.changed(), SHOW_AGAIN_MS);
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
