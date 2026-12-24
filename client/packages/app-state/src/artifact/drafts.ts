// One open editor's hold on a canvas draft, on the web and the phone: where it starts, and saving, publishing and
// discarding it while the same canvas may be open in another tab or on another device. Text this editor has not seen
// is never replaced, published or discarded: the person chooses first.
import type { ApiError, Client } from "@cadenza/app-transport";
import type { FileRef, PublishOutput } from "@cadenza/app-transport/api";
import { canvasReaders } from "./readers.ts";
import { readersLine } from "./wording.ts";

/** What a draft holds. */
export interface DraftText {
  title: string;
  body: string;
  files: FileRef[];
}

/** A draft as the server has it now. */
interface SavedDraft {
  id: string;
  /** Missing from a server before 0.3.2, which can't tell two editors apart. */
  revision?: number;
  /** The published version its text was made from, when that is known. */
  base?: number;
  text: DraftText;
}

/** The three ways out when another editor's text is there. */
export type DraftChoice = "both" | "mine" | "theirs";

/** The words both apps show then. */
export const draftConflictWords = {
  what: "This draft was also changed in another tab or on another device. Your text here is not saved.",
  both: "Keep both",
  mine: "Use this text",
  theirs: "Use the other text",
  kept: "Your text is a new draft. The other one is unchanged.",
} as const;

/** Another editor's text is there; nothing was written over it. */
export class DraftConflict extends Error {
  constructor() {
    super(draftConflictWords.what);
    this.name = "DraftConflict";
  }
}

/**
 * The draft was gone, or its canvas too, so the text was saved as a new draft, or the canvas has a newer version than
 * the one the text was made from. Nothing was published: the person hears what publishing does now, and who can read
 * it, and presses Publish again. The editor calls told once this is on the screen.
 */
export class DraftMoved extends Error {
  constructor(canvas: string | undefined, readers: number | undefined) {
    const now = canvas
      ? "Your text is saved as a new draft of this canvas. Look at the latest version, then press Publish again to add yours."
      : "Your text is saved as a new canvas, not published yet. Press Publish again to publish it.";
    const who = readers === undefined ? "" : ` ${readersLine(readers)}`;
    super(`What you were editing was published, discarded or deleted somewhere else. ${now}${who}`);
    this.name = "DraftMoved";
  }
}

/** How long a publish may take: the editor is locked while it runs, and some phones never give up on a dead connection. */
const PUBLISH_WAIT_MS = 30_000;

/** Bound the check after saving even if the transport ignores abort. */
const TITLE_WAIT_MS = 1000;

/** The words when that is over: it may have arrived all the same. */
const NO_ANSWER =
  "The server didn't answer, so your text may be published or not. Look at the canvas, or press Publish again. Your text is kept.";

/** How many texts whose save got no answer are remembered. */
const REMEMBERED = 20;

function hasKind(e: unknown, kind: string): boolean {
  return e instanceof Error && (e as Partial<ApiError>).kind === kind;
}

/** Whether a call failed because what it names no longer exists. */
function isGone(e: unknown): boolean {
  return hasKind(e, "not_found");
}

/** Whether a publish was refused because the canvas has a newer version: only that refusal names the canvas. */
function isBehind(e: unknown): boolean {
  return hasKind(e, "conflict") && !!(e as Partial<ApiError>).artifactId;
}

/** Whether a failed save may have arrived all the same: no answer, half of one, or one from something in between. */
function mayHaveArrived(e: unknown): boolean {
  const { status = 0 } = e as Partial<ApiError>;
  return status < 400 || status >= 500;
}

/** A draft id as the server makes them. */
function madeUpId(random: (bytes: number) => Uint8Array): string {
  return `d_${Array.from(random(26), (b) => "abcdefghijklmnopqrstuvwxyz234567"[b % 32]).join("")}`;
}

function sameBodyAndFiles(a: DraftText, b: DraftText): boolean {
  const files = (d: DraftText) => d.files.map((f) => `${f.sha256} ${f.name}`).join("\n");
  return a.body === b.body && files(a) === files(b);
}

function sameText(a: DraftText, b: DraftText): boolean {
  return a.title === b.title && sameBodyAndFiles(a, b);
}

/** @internal Exported for its tests. Only the remote title may differ from a text this editor knows. */
export function canTakeTitle(seen: DraftText, remote: DraftText, sent: string, live: string): boolean {
  return sent === seen.title && live === seen.title && sameBodyAndFiles(seen, remote);
}

export class DraftHold {
  /** The draft the next save goes to; none until the first save of a new one. */
  id: string | undefined;
  /** The id the next new draft gets, the same in every try: a draft with it can only be this editor's own. */
  private newId: string;
  /** The draft is gone and the text went to a new one, or the canvas has a newer version; the person has not been told. */
  private moved = false;
  /** The newest version when Publish was refused; the person has not been told. */
  private newer: number | undefined;
  /** The other editor's draft, while the person has not chosen. */
  private theirs: SavedDraft | undefined;
  /** The revision this editor's text was made from. */
  private revision: number | undefined = 0;
  /**
   * The published version this editor's text was made from. It changes only when the person opens the canvas or its
   * draft (or goes on with the other text), hears of a newer version, or publishes one here: not when a save meets
   * the same text from another editor, which may have seen a version this person has not.
   */
  private base: number | undefined;
  /** The title this editor opened or accepted, independent of its own autosaves. */
  private openedTitle: string | undefined;
  private titleCheck: "needed" | "failed" | undefined;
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

  get conflict(): boolean {
    return !!this.theirs;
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
      this.base = saved.base;
      this.openedTitle = saved.text.title;
      return { text: this.follow(saved) };
    }
    const v = await this.client.call("thread-view", { params: { id: this.artifactId ?? "" } });
    const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
    this.base = latest?.seq;
    this.openedTitle = v.thread.title;
    const files = (latest?.attachments ?? []).flatMap((a) => (a.file ? [a.file] : []));
    return { text: { title: v.thread.title, body: latest?.summary ?? "", files }, version: v.posts.length };
  }

  /** Before there is a draft, no revision check can tell the editor about a rename. */
  private async currentTitle(id: string): Promise<string | undefined> {
    const ctl = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const timeout = new Promise<undefined>((resolve) => {
      timer = setTimeout(() => resolve(undefined), TITLE_WAIT_MS);
    });
    try {
      const read = this.client.call("thread-view", { params: { id }, signal: ctl.signal });
      return (await Promise.race([read, timeout]))?.thread.title;
    } catch {
      // The text is already saved. Publish will explain how to retry.
      return undefined;
    } finally {
      clearTimeout(timer);
      ctl.abort();
    }
  }

  /** A page may close before a read answers. Send the text first, then check the name of a newly started draft. */
  async saveEditor(latest: { current: DraftText }, show: (text: DraftText) => void): Promise<DraftText> {
    if (this.conflict) throw new DraftConflict();
    const sent = latest.current;
    const previous = this.id;
    try {
      await this.save(sent);
      if (this.id !== previous) this.titleCheck = "needed";
      if (this.titleCheck !== "needed" || !this.canvas || sent.title !== this.openedTitle) return sent;
      const title = await this.currentTitle(this.canvas);
      if (!title || title === sent.title) {
        this.titleCheck = title ? undefined : "failed";
        return sent;
      }
      const live = latest.current;
      if (live.title !== sent.title) return sent;
      const corrected = { ...live, title };
      await this.save(corrected);
      this.titleCheck = undefined;
      this.openedTitle = title;
      if (latest.current.title === sent.title) {
        latest.current = latest.current === live ? corrected : { ...latest.current, title };
        show(latest.current);
      }
      return corrected;
    } catch (e) {
      const { seen, theirs } = this;
      if (!(e instanceof DraftConflict) || !this.canvas || !seen || !theirs || theirs.id !== this.id) throw e;
      if (
        sent.title !== this.openedTitle ||
        ![seen, ...this.unanswered].some((t) => canTakeTitle(t, theirs.text, sent.title, latest.current.title))
      )
        throw e;
      this.follow(theirs);
      this.titleCheck = undefined;
      this.openedTitle = theirs.text.title;
      const merged = { ...latest.current, title: this.openedTitle };
      latest.current = merged;
      show(merged);
      await this.save(merged);
      return merged;
    }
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
    } catch (e) {
      if (isGone(e) && (id || this.artifactId)) {
        // Asked of the draft this save named: a publish that got through meanwhile has let go of it.
        if (!id) this.artifactId = undefined;
        this.startAnew();
        this.titleCheck = "needed";
        this.moved = true;
        return this.save(text);
      }
      if (!(await this.caughtUp(e, text))) return this.save(text);
    }
  }

  /**
   * Publishes the text just saved. Publishes nothing and throws DraftConflict when another one is there by now, or
   * DraftMoved, until told is called, when the text had to go to a new draft since the person last chose where it goes, or when the
   * canvas has a newer version than the text was made from.
   */
  async publish(text: DraftText): Promise<PublishOutput> {
    if (this.theirs) throw new DraftConflict();
    if (this.titleCheck === "failed" && this.canvas && text.title === this.openedTitle) {
      this.titleCheck = "needed";
      throw new Error("Your draft is saved. The canvas title couldn't be checked. Press Publish again to retry.");
    }
    if (this.moved) {
      const readers = await canvasReaders(this.client, this.artifactId);
      this.newer = this.baseVersion && (await this.latestVersion());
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
      this.base = out.version;
      return out;
    } catch (e) {
      if (isBehind(e)) this.moved = true;
      else if (isGone(e)) {
        this.seen = undefined;
        await this.save(text);
        if (!this.moved) throw e;
      } else if (!(await this.caughtUp(e, text))) await this.save(text);
      return this.publish(text);
    }
  }

  /**
   * The person has DraftMoved on the screen: the next publish goes through. Never called for an editor that was left
   * before. True when the draft is to be saved again, so that it has the version the person heard of.
   */
  told(): boolean {
    const { newer } = this;
    this.moved = false;
    this.newer = undefined;
    if (!newer || newer === this.base) return false;
    this.base = newer;
    return true;
  }

  /** Discards the draft; one already gone counts as discarded, one changed elsewhere is a DraftConflict. */
  async discard(): Promise<void> {
    if (!this.id) return;
    try {
      const saved = await this.current(this.id);
      if (saved) this.meet(saved);
      await this.client.call("draft-discard", { params: { id: this.id }, query: { revision: this.revision } });
    } catch (e) {
      if (!isGone(e)) {
        await this.caughtUp(e);
        return this.discard();
      }
    }
    this.startAnew();
    this.moved = false;
  }

  /** Settles a conflict: which text the editor goes on with. The caller saves it unless it is theirs. */
  settle(choice: DraftChoice, mine: DraftText): DraftText {
    const theirs = this.theirs;
    if (!theirs) return mine;
    this.moved = false;
    if (choice !== "both") {
      const text = this.follow(theirs);
      // Mine is chosen over the other draft, not over a version published since.
      if (choice === "mine" && (!this.canvas || mine.title !== this.openedTitle)) return mine;
      this.openedTitle = text.title;
      if (choice === "mine") return text.title === mine.title ? mine : { ...mine, title: text.title };
      this.base = theirs.base;
      return text;
    }
    this.theirs = undefined;
    this.unanswered = [];
    this.artifactId = undefined;
    this.startAnew();
    return mine;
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
    const timer = setTimeout(() => ctl.abort(), PUBLISH_WAIT_MS);
    try {
      return await this.client.call("draft-publish", {
        params: { id: this.id ?? "" },
        query: { revision: this.revision, base_version: this.baseVersion },
        signal: ctl.signal,
      });
    } catch (e) {
      throw ctl.signal.aborted ? new Error(NO_ANSWER) : e;
    } finally {
      clearTimeout(timer);
    }
  }

  private async latestVersion(): Promise<number> {
    const { posts } = await this.client.call("thread-view", { params: { id: this.artifactId ?? "" } });
    return Math.max(...posts.map((p) => p.seq));
  }

  private async send(text: DraftText): Promise<SavedDraft> {
    try {
      // Read in here: an empty answer is one that got lost.
      const { id, revision } = await this.client.call("draft-save", {
        body: {
          id: this.id,
          new_id: this.id ? undefined : this.newId,
          artifact_id: this.artifactId,
          ...text,
          revision: this.revision,
          base_version: this.baseVersion,
        },
        keepalive: true,
      });
      return { id, revision, text };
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
  private async caughtUp(e: unknown, text?: DraftText): Promise<boolean> {
    if (!hasKind(e, "conflict")) throw e;
    // A new canvas's first save is refused when an earlier try of it arrived.
    const saved = await this.current(this.id ?? (this.artifactId ? undefined : this.newId)).catch((gone: unknown) => {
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
    this.theirs = undefined;
    this.unanswered = [];
    return saved.text;
  }

  /** The draft with this id, or the canvas's one draft. */
  private async current(id?: string): Promise<SavedDraft | undefined> {
    let at = id;
    if (!at) {
      const { drafts, revisions } = await this.client.call("drafts");
      this.old = !revisions;
      at = drafts.find((d) => d.artifact_id && d.artifact_id === this.artifactId)?.id;
    }
    if (!at) return undefined;
    const d = await this.client.call("draft", { params: { id: at } });
    return { id: d.id, revision: d.revision, base: d.base_version, text: { title: d.title, body: d.body, files: d.files } };
  }
}
