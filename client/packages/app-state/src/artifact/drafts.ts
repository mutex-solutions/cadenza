// One open editor's hold on a canvas draft, on the web and the phone: where it starts, and saving, publishing and
// discarding it while the same canvas may be open in another tab or on another device. Text this editor has not seen
// is never replaced, published or discarded: the person chooses first.
import type { ApiError, Client } from "@cadenza/app-transport";
import type { FileRef, PublishOutput } from "@cadenza/app-transport/api";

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

/** How many texts whose save got no answer are remembered, and how many drafts are searched for them. */
const REMEMBERED = 20;

function hasKind(e: unknown, kind: string): boolean {
  return e instanceof Error && (e as Partial<ApiError>).kind === kind;
}

/** Whether a call failed because what it names no longer exists. */
function isGone(e: unknown): boolean {
  return hasKind(e, "not_found");
}

/** Whether a failed save may have arrived all the same: no answer, or one from something in between. */
function mayHaveArrived(e: unknown): boolean {
  const { offline, status = 0 } = e as Partial<ApiError>;
  return !!offline || status >= 500;
}

function sameText(a: DraftText, b: DraftText): boolean {
  const files = (d: DraftText) => d.files.map((f) => `${f.sha256} ${f.name}`).join("\n");
  return a.title === b.title && a.body === b.body && files(a) === files(b);
}

export class DraftHold {
  /** The draft the next save goes to; none until the first save of a new one. */
  id: string | undefined;
  /** The other editor's draft, while the person has not chosen. */
  private theirs: SavedDraft | undefined;
  /** The revision this editor's text was made from. */
  private revision: number | undefined;
  /** The server's text this editor last showed or wrote. */
  private seen: DraftText | undefined;
  /** Texts whose save got no answer: one of them may be there, and then it is no one else's. */
  private unanswered: DraftText[] = [];
  /** The server is too old to check revisions. */
  private old = false;

  constructor(
    private readonly client: Client,
    private artifactId?: string,
  ) {}

  get conflict(): boolean {
    return !!this.theirs;
  }

  /** The published canvas the text belongs to; none for a new one, also once it was kept as one. */
  get canvas(): string | undefined {
    return this.artifactId;
  }

  /** Whether a save is one request, which can outlive the page. An old server is asked first what is there. */
  get savesAtOnce(): boolean {
    return !!this.id && !this.old && !this.theirs;
  }

  /** The draft asked for, your draft of the canvas, its published version (with its number), or empty. */
  async open(draftId?: string): Promise<{ text: DraftText; version?: number }> {
    if (!draftId && !this.artifactId) return { text: { title: "", body: "", files: [] } };
    const saved = await this.current(draftId);
    if (saved) return { text: this.follow(saved) };
    this.revision = 0;
    const v = await this.client.call("thread-view", { params: { id: this.artifactId ?? "" } });
    const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
    const files = (latest?.attachments ?? []).flatMap((a) => (a.file ? [a.file] : []));
    return { text: { title: v.thread.title, body: latest?.summary ?? "", files }, version: v.posts.length };
  }

  /**
   * Saves the text. If the draft is gone it starts a new one, of a new canvas if the canvas is gone too. Throws
   * DraftConflict, and writes nothing, when a text this editor has not seen is there.
   */
  async save(text: DraftText): Promise<void> {
    if (this.theirs) throw new DraftConflict();
    try {
      await this.lookFirst(text);
      const out = await this.send(text);
      this.follow({ id: out.id, revision: out.revision, text });
    } catch (e) {
      if (isGone(e) && (this.id || this.artifactId)) {
        if (this.id) this.id = undefined;
        else this.artifactId = undefined;
        this.revision = this.artifactId ? 0 : undefined;
        return this.save(text);
      }
      if (!(await this.caughtUp(e, text))) return this.save(text);
    }
  }

  /** Publishes the text just saved; throws DraftConflict, and publishes nothing, when another one is there by now. */
  async publish(text: DraftText): Promise<PublishOutput> {
    if (this.theirs) throw new DraftConflict();
    if (this.old) {
      const saved = await this.current(this.id);
      if (saved) this.meet(saved);
    }
    try {
      return await this.client.call("draft-publish", { params: { id: this.id ?? "" }, query: { revision: this.revision } });
    } catch (e) {
      if (!(await this.caughtUp(e, text))) await this.save(text);
      return this.publish(text);
    }
  }

  /** Discards the draft; one already gone counts as discarded, one changed elsewhere is a DraftConflict. */
  async discard(): Promise<void> {
    if (!this.id) return;
    try {
      const saved = await this.current(this.id);
      if (saved) this.meet(saved);
      await this.client.call("draft-discard", { params: { id: this.id } });
    } catch (e) {
      if (!isGone(e)) throw e;
    }
    this.id = undefined;
    this.revision = this.artifactId ? 0 : undefined;
  }

  /** Settles a conflict: which text the editor goes on with. The caller saves it unless it is theirs. */
  settle(choice: DraftChoice, mine: DraftText): DraftText {
    const theirs = this.theirs;
    if (!theirs) return mine;
    if (choice !== "both") {
      const text = this.follow(theirs);
      return choice === "mine" ? mine : text;
    }
    this.theirs = undefined;
    this.unanswered = [];
    this.id = undefined;
    this.artifactId = undefined;
    this.revision = undefined;
    return mine;
  }

  private async send(text: DraftText) {
    try {
      return await this.client.call("draft-save", {
        body: { id: this.id, artifact_id: this.artifactId, ...text, revision: this.revision },
        keepalive: true,
      });
    } catch (e) {
      if (mayHaveArrived(e)) {
        // The first one is the likeliest to have arrived before the connection went.
        if (this.unanswered.length >= REMEMBERED) this.unanswered.splice(1, 1);
        this.unanswered.push(text);
      }
      throw e;
    }
  }

  /** Finds what a save would replace or repeat where the server can't refuse it. */
  private async lookFirst(text: DraftText): Promise<void> {
    if (this.id || this.artifactId) {
      const saved = this.old ? await this.current(this.id) : undefined;
      if (saved) this.meet(saved, text);
      return;
    }
    const saved = this.unanswered.length ? await this.arrived() : undefined;
    if (saved) this.follow(saved);
  }

  /** The new canvas's draft that a save without an answer made, if it did. */
  private async arrived(): Promise<SavedDraft | undefined> {
    const { drafts } = await this.client.call("drafts");
    const like = drafts.filter((d) => !d.artifact_id && this.unanswered.some((t) => t.title === d.title));
    for (const { id } of like.slice(0, REMEMBERED)) {
      const saved = await this.current(id).catch((e: unknown) => {
        if (!isGone(e)) throw e;
        return undefined;
      });
      if (saved && this.unanswered.some((t) => sameText(saved.text, t))) return saved;
    }
    return undefined;
  }

  /**
   * After a refusal, takes over the draft's revision: true when the draft already has this text, false when it had
   * one this editor knows. Throws DraftConflict for another text, and the error itself when it is another refusal.
   */
  private async caughtUp(e: unknown, text: DraftText): Promise<boolean> {
    if (!hasKind(e, "conflict")) throw e;
    const saved = await this.current(this.id);
    // Another refusal, e.g. too many drafts.
    if (!saved || saved.revision === this.revision) throw e;
    this.meet(saved, text);
    return sameText(saved.text, text);
  }

  /** Goes on from the draft as it is now if this editor knows its text; otherwise the person has to choose. */
  private meet(saved: SavedDraft, mine?: DraftText): void {
    if (![mine, this.seen, ...this.unanswered].some((t) => t && sameText(saved.text, t))) {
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
    return { id: d.id, revision: d.revision, text: { title: d.title, body: d.body, files: d.files } };
  }
}
