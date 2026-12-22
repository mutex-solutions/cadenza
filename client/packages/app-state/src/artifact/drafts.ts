// Saving and discarding a canvas draft that may be open in another tab or on another device.
import type { ApiError, Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";

/** What a draft holds. */
export interface DraftText {
  title: string;
  body: string;
  files: FileRef[];
}

/** Whether a call failed because what it names is gone: published, discarded or deleted, maybe elsewhere. */
export function isGone(e: unknown): boolean {
  return e instanceof Error && (e as Partial<ApiError>).kind === "not_found";
}

/**
 * Saves a draft and returns its id. If the draft is gone the text goes to a new draft of the same canvas, and if the
 * canvas is gone too to the draft of a new one: someone may still be typing in it, and their text must land somewhere.
 */
export async function saveDraft(client: Client, to: { draftId?: string; artifactId?: string }, text: DraftText): Promise<string> {
  const save = async (id?: string, artifact_id?: string) => (await client.call("draft-save", { body: { id, artifact_id, ...text } })).id;
  try {
    return await save(to.draftId, to.artifactId);
  } catch (e) {
    if (!isGone(e)) throw e;
    if (to.draftId) return saveDraft(client, { artifactId: to.artifactId }, text);
    if (to.artifactId) return saveDraft(client, {}, text);
    throw e;
  }
}

/** Discards a draft; one that is already gone counts as discarded. */
export async function discardDraft(client: Client, draftId: string): Promise<void> {
  try {
    await client.call("draft-discard", { params: { id: draftId } });
  } catch (e) {
    if (!isGone(e)) throw e;
  }
}
