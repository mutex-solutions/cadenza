// What was written or accepted on this device, told by its own requests: such a row joins the list at once, and only
// what others added waits behind the New button.
import type { Client } from "@cadenza/app-transport";
import type { DraftOutput, Event, PublishOutput, SharedItem } from "@cadenza/app-transport/api";

export interface OwnWork {
  client: Client;
  /** The artifact an event is about, when it comes from a draft saved here: the server also keeps notes by itself. */
  own: (e: Event) => string | undefined;
}

/** The calls by which somebody takes what was shared with them. */
const TAKES: ReadonlySet<string> = new Set(["shared-decide", "share-link-accept"]);

/** The library row of something shared that this answer let in; a decline or a block lets in nothing. */
const letIn = (it: SharedItem) => (it.state === "accepted" ? it.id : undefined);

/** A client that calls `mine` with each artifact written or accepted through it, once the server has it. */
export function ownWork(client: Client, mine: (artifactId: string) => void): OwnWork {
  const drafts = new Set<string>();
  const call: Client["call"] = async (name, ...args) => {
    const out = await client.call(name, ...args);
    if (name === "draft-save") drafts.add((out as DraftOutput).id);
    const { id } = (args[0] as { params?: { id?: string } } | undefined)?.params ?? {};
    const wrote =
      name === "draft-publish"
        ? (out as PublishOutput).artifact_id
        : name === "artifact-rename" || name === "artifact-put-back"
          ? id
          : TAKES.has(name)
            ? letIn(out as SharedItem)
            : undefined;
    if (wrote) mine(wrote);
    return out;
  };
  return { client: { ...client, call }, own: (e) => (e.ref && drafts.has(e.ref) ? e.thread || undefined : undefined) };
}
