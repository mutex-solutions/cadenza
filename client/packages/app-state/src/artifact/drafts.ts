// One open editor's hold on a canvas draft, on the web and the phone: where it starts, and saving it while the same
// draft may be open in another tab or on another device.
import type { ApiError, Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";

/** What a draft holds. */
export interface DraftText {
  title: string;
  body: string;
  files: FileRef[];
}

/** A draft as the server has it now. */
interface SavedDraft {
  id: string;
  /** Missing from a server too old to tell two editors apart. */
  revision?: number;
  text: DraftText;
}

/** The three ways out when one draft was changed in two places. */
export type DraftChoice = "both" | "mine" | "theirs";

/** The words both apps show then. */
export const draftConflictWords = {
  what: "This draft was also changed in another tab or on another device. Your text here is not saved.",
  both: "Keep both",
  mine: "Use this text",
  theirs: "Use the other text",
  kept: "Your text is a new draft. The other one is unchanged.",
} as const;

/** Someone else's save came first; nothing was written over it. */
export class DraftConflict extends Error {
  constructor() {
    super(draftConflictWords.what);
    this.name = "DraftConflict";
  }
}

function hasKind(e: unknown, kind: string): boolean {
  return e instanceof Error && (e as Partial<ApiError>).kind === kind;
}

/** Whether a call failed because what it names no longer exists. */
function isGone(e: unknown): boolean {
  return hasKind(e, "not_found");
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
  /** Text whose save got no answer: it may have arrived, and then it is no one else's. */
  private unanswered: DraftText | undefined;

  constructor(
    private readonly client: Client,
    private artifactId?: string,
  ) {}

  get conflict(): boolean {
    return !!this.theirs;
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
   * DraftConflict, and writes nothing, when another editor saved since this one last saw the draft.
   */
  async save(text: DraftText): Promise<void> {
    if (this.theirs) throw new DraftConflict();
    try {
      const out = await this.client.call("draft-save", {
        body: { id: this.id, artifact_id: this.artifactId, ...text, revision: this.revision },
        keepalive: true,
      });
      this.id = out.id;
      this.revision = out.revision;
      this.unanswered = undefined;
    } catch (e) {
      if (isGone(e) && (this.id || this.artifactId)) {
        if (this.id) this.id = undefined;
        else this.artifactId = undefined;
        this.revision = this.artifactId ? 0 : undefined;
        return this.save(text);
      }
      if ((e as Partial<ApiError>).offline) this.unanswered ??= text;
      if (!hasKind(e, "conflict")) throw e;
      const saved = await this.current(this.id);
      // Another refusal, e.g. too many drafts.
      if (!saved || saved.revision === this.revision) throw e;
      const before = this.unanswered;
      if (sameText(saved.text, text)) this.follow(saved);
      else if (before && sameText(saved.text, before)) {
        this.follow(saved);
        return this.save(text);
      } else {
        this.theirs = saved;
        throw new DraftConflict();
      }
    }
  }

  /** Discards the draft; one already gone counts as discarded, one changed elsewhere is a DraftConflict. */
  async discard(): Promise<void> {
    if (!this.id) return;
    try {
      const saved = this.revision === undefined ? undefined : await this.current(this.id);
      if (saved && saved.revision !== this.revision) {
        this.theirs = saved;
        throw new DraftConflict();
      }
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
    this.unanswered = undefined;
    this.id = undefined;
    this.artifactId = undefined;
    this.revision = undefined;
    return mine;
  }

  private follow(saved: SavedDraft): DraftText {
    this.id = saved.id;
    this.revision = saved.revision;
    this.theirs = undefined;
    this.unanswered = undefined;
    return saved.text;
  }

  /** The draft with this id, or the canvas's one draft. */
  private async current(id?: string): Promise<SavedDraft | undefined> {
    const at = id ?? (await this.client.call("drafts")).drafts.find((d) => d.artifact_id && d.artifact_id === this.artifactId)?.id;
    if (!at) return undefined;
    const d = await this.client.call("draft", { params: { id: at } });
    return { id: d.id, revision: d.revision, text: { title: d.title, body: d.body, files: d.files } };
  }
}
