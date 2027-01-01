// A fake server for notes that save themselves, as the 0.3.7 server answers: saves by revision, versions it keeps by
// itself, agents' versions, older apps' drafts. For tests of the hold and of the pages around it.
import type { Author, FileRef, MadeBy } from "@cadenza/app-transport/api";

interface Reply {
  status?: number;
  body?: unknown;
}

interface SaveBody {
  id?: string;
  new_id?: string;
  artifact_id?: string;
  title: string;
  body: string;
  files?: FileRef[];
  revision?: number;
  base_version?: number;
  base_title?: string;
  live?: boolean;
  only_you?: boolean;
}

interface NoteSaveBody {
  save_id?: string;
  base_version: number;
  body: string;
  files?: FileRef[];
  written_on?: number;
}

interface DraftRow {
  artifact_id?: string;
  title: string;
  body: string;
  files: FileRef[];
  revision: number;
  base_version: number;
  live: boolean;
  kept: number;
  only_you: boolean;
  updated_at: number;
}

interface Version {
  written_on?: number;
  save_id?: string;
  title: string;
  body: string;
  files: FileRef[];
  by: MadeBy;
  author?: Author;
}

interface Note {
  versions: Version[];
  hidden: boolean;
  deleted?: boolean;
}

export interface Call {
  method: string;
  path: string;
  query: URLSearchParams;
  body: unknown;
}

const refuse = (status: number, kind: string, artifact_id?: string, more?: { reason: string; message: string }): Reply => ({
  status,
  body: { error: { kind, message: kind, ...(artifact_id && { artifact_id }), ...more } },
});

export const HUMAN: MadeBy = { kind: "owner" };
export const CODEX: MadeBy = { kind: "agent", agent: "codex", machine: "vm-03", session_id: "s_1" };

const YOU: Author = { id: "", handle: "mai", name: "Mai", server: "", you: true };

export function noteServer(extra?: (call: Call) => Reply | undefined): NoteServer {
  return new NoteServer(extra);
}

class NoteServer {
  readonly drafts = new Map<string, DraftRow>();
  readonly notes = new Map<string, Note>();
  readonly calls: Call[] = [];
  readonly state = {
    /** No answer at all: the network is away. */
    down: false,
    /** The next save arrives, and its answer is lost. */
    loseAnswer: false,
    /** What happens elsewhere just before the next save arrives. */
    before: undefined as (() => void) | undefined,
    clock: 1000,
    /** The owner writes in the note, so nobody else's save is taken. */
    ownerWrites: false,
    /** A server before 0.3.16: it doesn't say whether somebody wrote a note's title. */
    untold: false,
  };

  constructor(private readonly extra: (call: Call) => Reply | undefined = () => undefined) {}

  private draftOf(artifactId: string) {
    return [...this.drafts].find(([, d]) => d.artifact_id === artifactId);
  }

  private latest(artifactId?: string): number {
    return artifactId ? (this.notes.get(artifactId)?.versions.length ?? 0) : 0;
  }

  /** Keeps a live draft's text as the next version when it is new. True when it made one. */
  private keep(d: DraftRow, written_on = 0): boolean {
    if (!d.live || d.kept === d.revision) return false;
    d.kept = d.revision;
    if (!d.title.trim() && !d.body.trim()) return false;
    if (!d.artifact_id) {
      d.artifact_id = `t_${this.notes.size + 1}`;
      this.notes.set(d.artifact_id, { versions: [], hidden: d.only_you });
    }
    const note = this.notes.get(d.artifact_id)!;
    const last = note.versions.at(-1);
    if (last && last.title === d.title && last.body === d.body && JSON.stringify(last.files) === JSON.stringify(d.files)) return false;
    note.versions.push({
      title: d.title || d.body.split("\n")[0]!.replace(/^#+\s*/, ""),
      body: d.body,
      files: d.files,
      by: HUMAN,
      written_on,
    });
    d.base_version = note.versions.length;
    return true;
  }

  private write(b: SaveBody, id: string, d: DraftRow, status: number): Reply {
    const next = { title: b.title, body: b.body, files: b.files ?? [], live: !!b.live };
    // A save of what the draft has already leaves it as it is.
    const same = status === 200 && JSON.stringify(next) === JSON.stringify({ title: d.title, body: d.body, files: d.files, live: d.live });
    if (!same) Object.assign(d, next, { revision: d.revision + 1, updated_at: ++this.state.clock });
    this.drafts.set(id, d);
    return {
      status,
      body: {
        id,
        title: d.title || undefined,
        revision: d.revision,
        updated_at: d.updated_at,
        artifact_id: d.artifact_id,
        base_version: d.base_version,
      },
    };
  }

  private save(b: SaveBody): Reply {
    if (b.id) {
      const d = this.drafts.get(b.id);
      if (!d || (d.artifact_id && this.notes.get(d.artifact_id)?.deleted)) return refuse(404, "not_found");
      if (b.revision !== d.revision) {
        this.keep(d);
        return refuse(409, "conflict", d.artifact_id);
      }
      if (b.live && !d.live && d.artifact_id && b.base_version !== this.latest(d.artifact_id))
        return refuse(409, "conflict", d.artifact_id);
      if (b.live && !d.live && !d.artifact_id) d.only_you = true;
      return this.write(b, b.id, d, 200);
    }
    const fresh = { title: "", body: "", files: [], revision: 0, base_version: 0, live: false, kept: 0, updated_at: 0 };
    if (b.artifact_id) {
      const note = this.notes.get(b.artifact_id);
      if (!note || note.deleted) return refuse(404, "not_found");
      const there = this.draftOf(b.artifact_id);
      if (there) {
        this.keep(there[1]);
        return refuse(409, "conflict", b.artifact_id);
      }
      if (b.base_version !== this.latest(b.artifact_id)) return refuse(409, "conflict", b.artifact_id);
      // A title still as the editor found it follows a rename.
      if (b.title === b.base_title) b = { ...b, title: note.versions.at(-1)?.title ?? b.title };
      return this.write(
        b,
        b.new_id ?? `d_${this.drafts.size + 1}`,
        { ...fresh, artifact_id: b.artifact_id, base_version: this.latest(b.artifact_id), only_you: false },
        201,
      );
    }
    if (!b.new_id || this.drafts.has(b.new_id)) return refuse(409, "conflict");
    return this.write(b, b.new_id, { ...fresh, only_you: !!b.only_you }, 201);
  }

  /** A save of somebody who may edit the note, who is "you" here: a version, or the latest when it says the same. */
  private saveNote(id: string, b: NoteSaveBody): Reply {
    const note = this.notes.get(id);
    if (!note || note.deleted) return refuse(404, "not_found");
    const d = this.reader && this.draftOf(id)?.[1];
    if (d && d.live && d.kept !== d.revision) {
      if (this.state.ownerWrites) return refuse(409, "conflict", id, { reason: "writing", message: "Long is writing in this note now" });
      this.keep(d);
    }
    const last = note.versions.at(-1);
    const files = b.files ?? [];
    const same = last?.body === b.body && JSON.stringify(last.files) === JSON.stringify(files);
    if (!same && b.base_version !== note.versions.length)
      return refuse(409, "conflict", id, { reason: "stale", message: "The note was changed meanwhile" });
    if (!same && this.state.ownerWrites)
      return refuse(409, "conflict", id, { reason: "writing", message: "Long is writing in this note now" });
    if (!same) {
      note.versions.push({
        title: last?.title ?? "",
        body: b.body,
        files,
        save_id: b.save_id,
        by: { kind: "person" },
        author: this.names[this.reader ?? ""] ?? YOU,
        written_on: b.written_on,
      });
      if (d) Object.assign(d, { body: b.body, files, revision: d.revision + 1, kept: d.revision + 1, base_version: note.versions.length });
    }
    return { status: 201, body: { artifact_id: id, post_id: `p_${note.versions.length}`, version: note.versions.length } };
  }

  /** Whose request is answered, when several people are in the notes: "" is the owner. Without it "you" is Mai. */
  private reader: string | undefined;
  private names: Record<string, Author> = {};

  /** The server as one of several people reaches it: the owner, or who the owner lets edit. */
  as(handle: string, name = ""): typeof globalThis.fetch {
    if (handle) this.names[handle] = { id: "", handle, name, server: "" };
    return (...args) => {
      this.reader = handle;
      // It answers before it gives its promise back.
      const out = this.fetch(...args);
      this.reader = undefined;
      return out;
    };
  }

  private view(id: string): Reply {
    const note = this.notes.get(id);
    if (!note || note.deleted) return refuse(404, "not_found");
    const { reader } = this;
    const there = reader ? undefined : this.draftOf(id);
    const d = there?.[1];
    return {
      body: {
        thread: { id, title: note.versions.at(-1)?.title ?? "", kind: "canvas", posts: note.versions.length },
        posts: note.versions.map((v, i) => ({
          id: `p_${i + 1}`,
          seq: i + 1,
          title: v.title,
          summary: v.body,
          attachments: v.files.map((file) => ({ file })),
          created_at: i + 1,
          made_by: v.by,
          save_id: reader === undefined || reader === v.author?.handle ? v.save_id : undefined,
          ...(v.written_on && v.written_on < i && { base_version: v.written_on }),
          ...(v.author && { author: reader === undefined ? v.author : { ...v.author, you: v.author.handle === reader } }),
        })),
        questions: [],
        replies: [],
        // With text that is no version yet, nothing is said.
        ...(!this.state.untold && !(d?.live && d.kept !== d.revision) && { titled: !d?.live || !!d.title.trim() }),
        ...(d && {
          draft: {
            id: there[0],
            revision: d.revision,
            base_version: d.base_version,
            live: d.live,
            dirty: d.kept !== d.revision,
            updated_at: d.updated_at,
          },
        }),
      },
    };
  }

  private oneDraft(call: Call, id: string, rest: string | undefined): Reply {
    const d = this.drafts.get(id);
    if (!d) return refuse(404, "not_found");
    const revision = Number(call.query.get("revision"));
    if (rest === "publish" && call.method === "POST") {
      if (revision !== d.revision) return refuse(409, "conflict", d.artifact_id);
      if (call.query.get("keep") !== "true") {
        d.live = true;
        d.kept = -1;
        this.keep(d);
        this.drafts.delete(id);
      } else {
        if (!d.live) return refuse(400, "invalid");
        this.keep(d, Number(call.query.get("written_on")));
      }
      const version = this.latest(d.artifact_id);
      return { status: 201, body: { artifact_id: d.artifact_id, post_id: version ? `p_${version}` : "", version } };
    }
    if (call.method === "DELETE") {
      if (revision !== d.revision) return refuse(409, "conflict");
      this.drafts.delete(id);
      return { body: { artifact_id: d.artifact_id ?? "" } };
    }
    const { kept, only_you, ...shown } = d;
    void only_you;
    return { body: { id, ...shown, created_at: 1, dirty: kept !== d.revision } };
  }

  private answer(call: Call): Reply {
    const { method, path } = call;
    if (method === "POST" && path === "/api/v1/drafts") {
      const act = this.state.before;
      this.state.before = undefined;
      act?.();
      const out = this.save(call.body as SaveBody);
      if (this.state.loseAnswer) {
        this.state.loseAnswer = false;
        throw new TypeError("network");
      }
      return out;
    }
    if (method === "GET" && path === "/api/v1/drafts") {
      const rows = [...this.drafts].filter(([, d]) => !(d.live && d.artifact_id && d.kept === d.revision));
      return {
        body: {
          revisions: true,
          drafts: rows.map(([id, d]) => ({
            id,
            artifact_id: d.artifact_id,
            title: d.title,
            updated_at: d.updated_at,
            live: d.live,
            dirty: d.kept !== d.revision,
          })),
        },
      };
    }
    const saved = /^\/api\/v1\/artifacts\/([^/]+)\/note$/.exec(path);
    if (saved && method === "POST") {
      const act = this.state.before;
      this.state.before = undefined;
      act?.();
      const out = this.saveNote(saved[1]!, call.body as NoteSaveBody);
      if (!this.state.loseAnswer) return out;
      this.state.loseAnswer = false;
      throw new TypeError("network");
    }
    const draft = /^\/api\/v1\/drafts\/([^/]+)(?:\/(\w+))?$/.exec(path);
    if (draft) return this.oneDraft(call, draft[1]!, draft[2]);
    const thread = /^\/api\/v1\/threads\/([^/]+)$/.exec(path);
    if (thread && method === "GET") return this.view(thread[1]!);
    if (this.reader !== undefined && path === "/api/v1/version")
      return { body: { version: "0.4.1", features: ["editing", "notes", "share"] } };
    if (this.reader !== undefined && path.endsWith("/sharing"))
      return { body: { role: this.reader ? "edit" : "owner", owner: { handle: "long", name: "Long" }, people: [] } };
    if (path === "/api/v1/version") return { body: { version: "0.3.7", features: ["editing", "notes"] } };
    return refuse(404, "not_found");
  }

  readonly fetch = (async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const url = new URL(String(input), "http://x");
    let body: unknown;
    try {
      body = typeof init.body === "string" ? JSON.parse(init.body) : undefined;
    } catch {
      body = init.body;
    }
    const call: Call = { method: init.method ?? "GET", path: url.pathname, query: url.searchParams, body };
    if (this.state.down) throw new TypeError("network");
    this.calls.push(call);
    const r = this.extra(call) ?? this.answer(call);
    return new Response(r.body === undefined ? "{}" : JSON.stringify(r.body), { status: r.status ?? 200 });
  }) as typeof globalThis.fetch;

  /** The saves that arrived, as sent. */
  readonly saves = () => this.calls.filter((c) => c.method === "POST" && c.path === "/api/v1/drafts").map((c) => c.body as SaveBody);
  /** The version and text sent, without the random receipt. */
  readonly memberSaves = () =>
    this.calls
      .filter((c) => c.method === "POST" && c.path.endsWith("/note"))
      .map((c) => {
        const { save_id: _, ...text } = c.body as NoteSaveBody;
        return text;
      });
  /** Somebody else adds a version; without an author it is the owner. */
  personPost(id: string, body: string, author?: Author): void {
    const note = this.notes.get(id);
    note?.versions.push({
      title: note.versions.at(-1)?.title ?? "T",
      body,
      files: [],
      by: { kind: author ? "person" : "owner" },
      ...(author && { author }),
    });
  }

  /** A note as it is after some versions. */
  note(id: string, ...bodies: string[]): void {
    this.notes.set(id, { versions: bodies.map((body) => ({ title: "T", body, files: [], by: HUMAN })), hidden: false });
  }

  /** The text now of a note: its draft's, or its latest version's. */
  text(id: string): string {
    return this.draftOf(id)?.[1].body ?? this.notes.get(id)?.versions.at(-1)?.body ?? "";
  }

  readonly versions = (id: string) => this.notes.get(id)?.versions.map((v) => v.body) ?? [];
  /** Five quiet minutes passed: every live draft with new text is kept. */
  idle(): void {
    for (const d of this.drafts.values()) this.keep(d);
  }

  /**
   * An agent, or with an author an invited person, adds a version made from the latest one. False when it was refused
   * because the owner wrote since.
   */
  agentPost(id: string, body: string, by: MadeBy = CODEX, author?: Author): boolean {
    const note = this.notes.get(id);
    if (!note) return false;
    const d = this.draftOf(id)?.[1];
    if (d?.live && this.keep(d)) return false;
    note.versions.push({ title: note.versions.at(-1)?.title ?? "T", body, files: [], by, ...(author && { author }) });
    if (d?.live) Object.assign(d, { body, revision: d.revision + 1, kept: d.revision + 1, base_version: note.versions.length });
    return true;
  }

  /** An app from before 0.3.7 saves a private draft on a note. */
  oldDraft(id: string, artifactId: string | undefined, body: string): void {
    this.drafts.set(id, {
      artifact_id: artifactId,
      title: "T",
      body,
      files: [],
      revision: 1,
      base_version: this.latest(artifactId),
      live: false,
      kept: 0,
      only_you: false,
      updated_at: ++this.state.clock,
    });
  }
}
