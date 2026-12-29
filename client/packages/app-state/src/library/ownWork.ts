// What was written or accepted on this device, told by its own requests: such a row joins the list at once, and only
// what others added waits behind the New button.
import type { Client } from "@cadenza/app-transport";
import type { DraftOutput, Event, PublishOutput, SharedItem } from "@cadenza/app-transport/api";

export interface OwnWork {
  client: Client;
  /** The artifact an event is about, when it comes from a draft saved here: the server also keeps notes by itself. */
  own: (e: Event) => string | undefined;
}

/** Where this device remembers what it saved, for when the app is loaded again. */
export interface KeptSaves {
  read(): string | null | undefined;
  write(text: string): void;
}

/** A first version can come after the app was loaded again: the server keeps a note by itself minutes after its last save. */
const REMEMBER_MS = 10 * 60_000;

/** The calls by which somebody takes what was shared with them. */
const TAKES: ReadonlySet<string> = new Set(["shared-decide", "share-link-accept"]);

/** The calls that answer with the artifact they made: a note's version, a filled template, an opened file or a saved copy. */
const MAKES: ReadonlySet<string> = new Set(["draft-publish", "page-new", "artifact-file-open"]);

/** The library row of something shared that this answer let in; a decline or a block lets in nothing. */
const letIn = (it: SharedItem) => (it.state === "accepted" ? it.id : undefined);

/** A client that calls `mine` with each artifact written or accepted through it, once the server has it. */
export function ownWork(client: Client, mine: (artifactId: string) => void, kept?: KeptSaves, now = Date.now): OwnWork {
  const drafts = new Set<string>();
  /** The drafts saved here lately, each with when. */
  const lately = (): [string, number][] => {
    try {
      const saves = JSON.parse(kept?.read() ?? "{}") as Record<string, number>;
      return Object.entries(saves).filter(([, at]) => now() - at < REMEMBER_MS);
    } catch {
      return []; // not ours to read
    }
  };
  const saved = (id: string) => {
    drafts.add(id);
    kept?.write(JSON.stringify({ ...Object.fromEntries(lately()), [id]: now() }));
  };
  const savedHere = (id: string) => drafts.has(id) || lately().some(([d]) => d === id);
  const call: Client["call"] = async (name, ...args) => {
    const out = await client.call(name, ...args);
    if (name === "draft-save") saved((out as DraftOutput).id);
    const { id } = (args[0] as { params?: { id?: string } } | undefined)?.params ?? {};
    const wrote = MAKES.has(name)
      ? (out as Partial<PublishOutput>).artifact_id
      : name === "artifact-rename" || name === "artifact-put-back"
        ? id
        : TAKES.has(name)
          ? letIn(out as SharedItem)
          : undefined;
    if (wrote) mine(wrote);
    return out;
  };
  return { client: { ...client, call }, own: (e) => (e.ref && savedHere(e.ref) ? e.thread || undefined : undefined) };
}
