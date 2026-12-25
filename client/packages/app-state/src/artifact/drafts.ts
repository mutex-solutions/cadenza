// One open editor's hold on a canvas draft, on the web and the phone: where it starts, and saving, publishing and
// discarding it while the same canvas may be open in another tab or on another device. Text this editor has not seen
// is never replaced, published or discarded: the person chooses first.
import type { ApiError, Client } from "@cadenza/app-transport";
import type { Event, PublishOutput } from "@cadenza/app-transport/api";
import { askServerHas } from "../serverFeatures.ts";
import {
  added,
  canTakeTitle,
  DraftConflict,
  draftConflictWords,
  DraftMoved,
  hasKind,
  isBehind,
  isGone,
  latestOf,
  madeUpId,
  mayHaveArrived,
  sameBodyAndFiles,
  sameText,
  type DraftChoice,
  type DraftText,
  type NewerVersion,
  type SavedDraft,
} from "./draftTexts.ts";
import { canvasReaders } from "./readers.ts";

/** What an editor knew of its draft, as plain data: kept with text that could not be saved, for when the app starts again. */
export interface HoldState {
  id?: string;
  newId: string;
  artifactId?: string;
  moved?: boolean;
  chosen?: boolean;
  unsure?: boolean;
  base?: number;
  openedTitle?: string;
  canvasTitle?: string;
  revision?: number;
  old?: boolean;
  seen?: DraftText;
  unanswered?: DraftText[];
}

/** How long an editor waits for Publish or Discard: some phones never give up on a dead connection. */
export const DRAFT_REQUEST_WAIT_MS = 30_000;

/** The words when that is over: it may have arrived all the same. */
const NO_ANSWER =
  "The server didn't answer, so your text may be published or not. Look at the canvas, or press Publish again. Your text is kept.";

/** How many texts whose save got no answer are remembered. */
const REMEMBERED = 20;

/** Whether a save failed for want of a connection or a working server, so that the same save can go through later. */
export function canSaveLater(e: unknown): boolean {
  const { status } = e as Partial<ApiError>;
  return status !== undefined && (status === 0 || status === 408 || status === 429 || status >= 500);
}

/**
 * Whether canvas may have a new version: an agent's, or one you published or put back somewhere else. No event means the
 * app was away and caught up.
 */
export function addsVersion(e: Event | undefined, canvas: string | undefined): boolean {
  return !e || ((e.kind === "post.added" || e.kind === "artifact.published") && !!canvas && e.thread === canvas);
}
export class DraftHold {
  /** The draft the next save goes to; none until the first save of a new one. */
  id: string | undefined;
  /** The id the next new draft gets, the same in every try: a draft with it can only be this editor's own. */
  private newId: string;
  /** The draft is gone and the text went to a new one; the person has not been told. */
  private moved = false;
  /** The person chose this text over a newer version, and it was not saved since. */
  private chosen = false;
  /** The newer version, while the person has not chosen. Saving goes on: the draft is only this person's. */
  private newer: NewerVersion | undefined;
  /** A publish is on its way: the newest version may be this editor's own. */
  private publishing = false;
  /** The canvas's draft, once its text goes on as a new canvas: discarded when that is saved. */
  private left: { id: string; revision?: number } | undefined;
  /** The other editor's draft, while the person has not chosen. */
  private theirs: SavedDraft | undefined;
  /** The revision this editor's text was made from. */
  private revision: number | undefined = 0;
  /**
   * The published version this editor's text was made from. It changes only when the person opens the canvas or its
   * draft (or goes on with the other text), chooses over a newer version, or publishes one here: not when a save meets
   * the same text from another editor, which may have seen a version this person has not.
   */
  private base: number | undefined;
  /** The title this editor opened or accepted, independent of its own autosaves. */
  private openedTitle: string | undefined;
  /** An existing draft may have a hand-written title, so opening it tells us no canvas name. */
  private canvasTitle: string | undefined;
  /** The text is from a draft that doesn't say its version: an older app saved it. */
  private unsure = false;
  /** The server's text this editor last showed or wrote. */
  private seen: DraftText | undefined;
  /** Texts whose save got no answer: one of them may be there, and then it is no one else's. */
  private unanswered: DraftText[] = [];
  /** The server is too old to check revisions. */
  private old = false;

  constructor(
    private readonly client: Client,
    private artifactId?: string,
    private readonly random = (bytes: number): Uint8Array => globalThis.crypto.getRandomValues(new Uint8Array(bytes)),
  ) {
    this.newId = madeUpId(random);
  }

  /** Goes on where an earlier editor stopped. A newer version is looked for again; the other editor's text is met by the next save. */
  static from(client: Client, s: HoldState, random?: (bytes: number) => Uint8Array): DraftHold {
    const hold = new DraftHold(client, s.artifactId, random);
    const { id, newId, moved = false, chosen = false, unsure = false, base, openedTitle, canvasTitle, revision, old = false } = s;
    const { seen, unanswered = [] } = s;
    Object.assign(hold, { id, newId, moved, chosen, unsure, base, openedTitle, canvasTitle, revision, old, seen, unanswered });
    return hold;
  }

  /**
   * What the next editor needs to know. The other editor's text is left out: the next save meets it again. Brief also
   * leaves out the texts this editor has seen, for a device short of room: the person may be asked once too often.
   */
  state(brief = false): HoldState {
    const { id, newId, artifactId, moved, chosen, unsure, base, openedTitle, canvasTitle, revision, old, seen, unanswered } = this;
    const known = { id, newId, artifactId, moved, chosen, unsure, base, openedTitle, canvasTitle, revision, old };
    // The first and the last are the likeliest to have arrived.
    return brief ? known : { ...known, seen, unanswered: unanswered.filter((_, i, all) => i === 0 || i === all.length - 1) };
  }

  /** The text went to a new draft, because the one it was in is gone. */
  get isMoved(): boolean {
    return this.moved;
  }

  /** Whether the person has to choose between texts. */
  get conflict(): boolean {
    return !!(this.theirs || this.newer);
  }

  /** Whether saving waits for that too: it would replace the other text. Over a newer version it goes on. */
  get blocked(): boolean {
    return !!this.theirs;
  }

  /** What to say then. */
  get question(): string | undefined {
    if (this.theirs) return draftConflictWords.what;
    return this.newer && `${added(this.newer)} Your text is still here.`;
  }

  /** The published canvas the text belongs to; none for a new one, also once it was kept as one. */
  get canvas(): string | undefined {
    return this.artifactId;
  }

  /** Whether this text is in the draft, as far as this editor knows. */
  has(text: DraftText): boolean {
    return !!this.id && !this.theirs && !!this.seen && sameText(this.seen, text);
  }

  /** The draft asked for, your draft of the canvas, its published version (with its number), or empty. */
  async open(draftId?: string): Promise<{ text: DraftText; version?: number }> {
    if (!draftId && !this.artifactId) return { text: { title: "", body: "", files: [] } };
    const saved = await this.current(draftId);
    if (saved) {
      this.madeFrom(saved);
      return { text: this.follow(saved) };
    }
    const v = await this.client.call("thread-view", { params: { id: this.artifactId ?? "" } });
    const latest = latestOf(v);
    this.base = latest.version || undefined;
    this.openedTitle = latest.text.title;
    this.canvasTitle = latest.text.title;
    return { text: latest.text, version: v.posts.length };
  }

  /**
   * Looks for a version published since the one the text was made from. The person has to choose (conflict) when they
   * wrote something; otherwise this returns the new text to show, and what to say. now is asked once the answer is here.
   */
  async look(now: () => { text: DraftText; written: boolean }): Promise<{ text: DraftText; said: string } | undefined> {
    const canvas = this.artifactId;
    if (!canvas || !(this.base || (await this.versionUnknown()))) return undefined;
    const newest = latestOf(await this.client.call("thread-view", { params: { id: canvas } }));
    // Meanwhile the text left this canvas, or a version was published here or is about to be.
    if (this.artifactId !== canvas || this.publishing || (this.base && newest.version <= this.base)) return undefined;
    // Answers can overtake each other: the person is asked about the newest version seen.
    if (this.newer && newest.version < this.newer.version) return undefined;
    const { text, written } = now();
    // A draft of a canvas with one version can only be from that one.
    if (!this.base && newest.version <= 1) {
      this.from(newest.version);
      return undefined;
    }
    if (sameText(newest.text, text) || (!written && !this.id)) {
      this.from(newest.version);
      this.openedTitle = newest.text.title;
      this.canvasTitle = newest.text.title;
      this.newer = undefined;
      return sameText(newest.text, text) ? undefined : { text: newest.text, said: `${added(newest)} You see it now.` };
    }
    this.newer = { ...newest, maybe: !this.base };
    return undefined;
  }

  /** Show the title the server saved without replacing anything typed while the save was in flight. */
  async saveEditor(latest: { current: DraftText }, show: (text: DraftText) => void): Promise<DraftText> {
    if (this.blocked) throw new DraftConflict();
    let sent = latest.current;
    try {
      await this.save(sent);
    } catch (e) {
      const { seen, theirs } = this;
      if (!(e instanceof DraftConflict) || !this.canvas || !theirs || theirs.id !== (this.id ?? this.newId)) throw e;
      if (
        sent.title !== this.openedTitle ||
        ![seen, ...this.unanswered].some((t) => t && canTakeTitle(t, theirs.text, sent.title, latest.current.title))
      )
        throw e;
      this.follow(theirs);
      this.openedTitle = theirs.text.title;
      sent = { ...latest.current, title: this.openedTitle };
      latest.current = sent;
      show(sent);
      await this.save(sent);
    }
    const saved = this.seen;
    if (!saved || saved.title === sent.title) return sent;
    if (latest.current.title === sent.title) {
      this.openedTitle = saved.title;
      latest.current = latest.current === sent ? saved : { ...latest.current, title: saved.title };
      show(latest.current);
    }
    return saved;
  }

  /**
   * Saves the text. If the draft is gone it starts a new one, of a new canvas if the canvas is gone too. Throws
   * DraftConflict, and writes nothing, when a text this editor has not seen is there.
   */
  async save(text: DraftText): Promise<void> {
    if (this.theirs) throw new DraftConflict();
    const { id } = this;
    try {
      await this.lookFirst(text);
      this.follow(await this.send(text));
      await this.dropLeft();
    } catch (e) {
      if (isGone(e) && (id || this.artifactId)) {
        // Asked of the draft this save named: a publish that got through meanwhile has let go of it.
        if (!id) this.artifactId = undefined;
        this.startAnew();
        // Chosen over the version the draft became, the text goes where the person expects.
        this.moved = !(id && this.chosen);
        return this.save(text);
      }
      if (!(await this.caughtUp(e, text))) return this.save(text);
    }
  }

  /**
   * Publishes the text just saved. Publishes nothing and throws DraftConflict when another one is there by now or the
   * canvas has a newer version than the text was made from, or DraftMoved, until told is called, when the text had to
   * go to a new draft since the person last chose where it goes.
   */
  async publish(text: DraftText, save = () => this.save(text)): Promise<PublishOutput> {
    if (!this.conflict && (this.moved || this.unsure)) await this.look(() => ({ text, written: true }));
    if (this.conflict) throw new DraftConflict(this.question);
    if (this.moved) {
      const readers = await canvasReaders(this.client, this.artifactId);
      throw new DraftMoved(this.artifactId, readers);
    }
    try {
      if (this.old) {
        const saved = await this.current(this.id);
        if (saved) this.meet(saved, text);
      }
      const out = await this.sendPublish();
      // What this editor writes next is made from the version it just published.
      this.startAnew();
      this.artifactId = out.artifact_id;
      this.from(out.version);
      return out;
    } catch (e) {
      if (isBehind(e)) {
        const { base } = this;
        await this.look(() => ({ text, written: true }));
        if (!this.newer && this.base === base) throw e;
      } else if (isGone(e)) {
        this.seen = undefined;
        await save();
        if (!this.moved) throw e;
      } else if (!(await this.caughtUp(e, text))) await save();
      return this.publish(text, save);
    }
  }

  /** The person has DraftMoved on the screen: the next publish goes through. Never called for an editor that was left before. */
  told(): void {
    this.moved = false;
  }

  /**
   * Discards the draft; one already gone counts as discarded, one changed elsewhere is a DraftConflict. Nobody pressed
   * Discard for an unasked one: a server before 0.3.2, which can't check that nothing changed meanwhile, keeps it.
   */
  async discard(signal?: AbortSignal, unasked = false): Promise<void> {
    // A save may have reached the server without returning the id it used.
    const id = this.id ?? (this.unanswered.length ? this.newId : undefined);
    if (!id) return;
    try {
      const saved = await this.current(id, signal);
      if (saved) this.meet(saved);
      if (unasked && this.old) throw new Error("This server can't tell whether the draft was changed.");
      await this.client.call("draft-discard", { params: { id }, query: { revision: this.revision }, ...(signal && { signal }) });
    } catch (e) {
      if (signal?.aborted) throw e;
      if (!isGone(e)) {
        await this.caughtUp(e, undefined, signal);
        return this.discard(signal, unasked);
      }
    }
    this.startAnew();
    this.unanswered = [];
    this.moved = false;
  }

  /**
   * Settles a conflict: which text the editor goes on with. The caller saves it unless it is theirs. Keep both makes
   * mine a new canvas's draft, and the other text stays where it is.
   */
  async settle(choice: DraftChoice, mine: DraftText): Promise<DraftText> {
    const { theirs, newer } = this;
    if (!theirs && !newer) return mine;
    if (choice === "both") {
      if (!theirs && this.id) this.left = { id: this.id, revision: this.revision };
      this.theirs = undefined;
      this.unanswered = [];
      this.artifactId = undefined;
      this.startAnew();
    } else if (theirs) {
      const text = this.follow(theirs);
      // Mine is chosen over the other draft, not over a version published since.
      if (choice === "theirs") {
        this.madeFrom(theirs);
        mine = text;
      } else if (this.canvas && mine.title === this.openedTitle) mine = this.retitled(mine, text.title);
    } else if (newer) {
      const { title } = newer.text;
      if (choice === "theirs") {
        await this.discard();
        this.openedTitle = title;
        mine = newer.text;
      } else if (mine.title === this.canvasTitle) mine = this.retitled(mine, title);
      this.canvasTitle = title;
      this.from(newer.version);
      this.chosen = choice === "mine";
    }
    this.moved = false;
    this.newer = undefined;
    return mine;
  }

  /** Mine under the name the canvas or its draft has now: the person did not write the old one. */
  private retitled(mine: DraftText, title: string): DraftText {
    this.openedTitle = title;
    return title === mine.title ? mine : { ...mine, title };
  }

  private from(version: number): void {
    this.base = version || undefined;
    this.unsure = false;
  }

  private madeFrom(draft: SavedDraft): void {
    this.base = draft.base;
    this.openedTitle = draft.text.title;
    this.unsure = !draft.base && !!this.artifactId;
  }

  /**
   * On an older server no draft says its version, and asking about each would say nothing. A server that can't say what
   * it is stops a publish: it could cover a version this person has not seen.
   */
  private async versionUnknown(): Promise<boolean> {
    return this.unsure && (await askServerHas(this.client, "editing"));
  }

  /** Mine is safe in its new draft, so the canvas's draft can go. If that fails it stays: twice is better than never. */
  private async dropLeft(): Promise<void> {
    const { left } = this;
    this.left = undefined;
    if (!left) return;
    await this.client.call("draft-discard", { params: { id: left.id }, query: { revision: left.revision } }).catch(() => undefined);
  }

  /** The next save starts a new draft. */
  private startAnew(): void {
    this.id = undefined;
    this.newId = madeUpId(this.random);
    this.revision = 0;
  }

  /** What the server is told of the base: nothing for a new canvas, also once the text was kept as one. */
  private get baseVersion(): number | undefined {
    return this.artifactId ? this.base : undefined;
  }

  private async sendPublish(): Promise<PublishOutput> {
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), DRAFT_REQUEST_WAIT_MS);
    this.publishing = true;
    try {
      return await this.client.call("draft-publish", {
        params: { id: this.id ?? "" },
        query: { revision: this.revision, base_version: this.baseVersion },
        signal: ctl.signal,
      });
    } catch (e) {
      throw ctl.signal.aborted ? new Error(NO_ANSWER) : e;
    } finally {
      this.publishing = false;
      clearTimeout(timer);
    }
  }

  private async send(text: DraftText): Promise<SavedDraft> {
    const baseTitle = this.canvas && !this.id ? this.canvasTitle : undefined;
    try {
      // Read in here: an empty answer is one that got lost.
      const { id, revision, title } = await this.client.call("draft-save", {
        body: {
          id: this.id,
          new_id: this.id ? undefined : this.newId,
          artifact_id: this.artifactId,
          ...text,
          revision: this.revision,
          base_version: this.baseVersion,
          base_title: baseTitle,
        },
        keepalive: true,
      });
      if (title !== undefined && text.title === baseTitle) this.canvasTitle = title;
      return { id, revision, text: title !== undefined && title !== text.title ? { ...text, title } : text };
    } catch (e) {
      if (mayHaveArrived(e)) {
        // The first one is the likeliest to have arrived before the connection went.
        if (this.unanswered.length >= REMEMBERED) this.unanswered.splice(1, 1);
        this.unanswered.push(text);
      }
      throw e;
    }
  }

  /** Finds what a save would replace on an old server, which can't refuse it. */
  private async lookFirst(text: DraftText): Promise<void> {
    if (!this.old || !(this.id || this.artifactId)) return;
    const saved = await this.current(this.id);
    if (saved) this.meet(saved, text);
  }

  /**
   * After a refusal, takes over the draft's revision: true when the draft already has this text, false when it had
   * one this editor knows. Throws DraftConflict for another text, and the error itself when it is another refusal.
   */
  private async caughtUp(e: unknown, text?: DraftText, signal?: AbortSignal): Promise<boolean> {
    if (!hasKind(e, "conflict")) throw e;
    // A new canvas's first save is refused when an earlier try of it arrived.
    const saved = await this.current(this.id ?? (this.artifactId ? undefined : this.newId), signal).catch((gone: unknown) => {
      if (!isGone(gone)) throw gone;
      return undefined;
    });
    // Another refusal, e.g. too many drafts.
    if (!saved || saved.revision === this.revision) throw e;
    this.meet(saved, text);
    return !!text && sameText(saved.text, text);
  }

  /** Goes on from the draft as it is now if this editor knows its text; otherwise the person has to choose. */
  private meet(saved: SavedDraft, mine?: DraftText): void {
    const matches = !mine && this.canvas && saved.id === this.id ? sameBodyAndFiles : sameText;
    if (![mine, this.seen, ...this.unanswered].some((t) => t && matches(saved.text, t))) {
      this.theirs = saved;
      throw new DraftConflict();
    }
    this.follow(saved);
  }

  private follow(saved: SavedDraft): DraftText {
    this.id = saved.id;
    this.revision = saved.revision;
    this.old = saved.revision === undefined;
    this.seen = saved.text;
    this.chosen = false;
    this.theirs = undefined;
    this.unanswered = [];
    return saved.text;
  }

  /** The draft with this id, or the canvas's one draft. */
  private async current(id?: string, signal?: AbortSignal): Promise<SavedDraft | undefined> {
    let at = id;
    if (!at) {
      const { drafts, revisions } = await this.client.call("drafts");
      this.old = !revisions;
      at = drafts.find((d) => d.artifact_id && d.artifact_id === this.artifactId)?.id;
    }
    if (!at) return undefined;
    const d = await this.client.call("draft", { params: { id: at }, ...(signal && { signal }) });
    return { id: d.id, revision: d.revision, base: d.base_version, text: { title: d.title, body: d.body, files: d.files } };
  }
}
