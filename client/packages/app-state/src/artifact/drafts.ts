// Saving and discarding a canvas draft that may be open in another tab or on another device.
import type { ApiError, Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";

/** What a draft holds. */
export interface DraftText {
  title: string;
  body: string;
  files: FileRef[];
}

/** Whether a call failed because what it names no longer exists. */
export function isGone(e: unknown): boolean {
  return e instanceof Error && (e as Partial<ApiError>).kind === "not_found";
}

/** Where an editor's text is saved. */
export interface DraftPlace {
  draftId?: string;
  /** The published canvas the text changes; none for a new canvas. */
  artifactId?: string;
  /** The canvas's own draft, when the text is kept as a new canvas's draft so as not to replace it. */
  other?: { draftId: string; artifactId: string };
}

/** What an editor says and offers while its canvas has another draft. */
export const OTHER_DRAFT = {
  text: "This canvas already has another draft, from another tab or device. Your text here is saved as a new canvas.",
  keep: "Keep as a new canvas",
  replace: "Replace the other draft",
  first: "Choose what to do with the other draft, then publish.",
} as const;

/**
 * Saves a draft and returns where it is now. If the draft is gone it starts a new one, of a new canvas if the canvas
 * is gone too, or has another draft: that one is never replaced here.
 */
export async function saveDraft(client: Client, { draftId, artifactId, other }: DraftPlace, text: DraftText): Promise<DraftPlace> {
  const save = (id?: string, artifact_id?: string) => client.call("draft-save", { body: { id, artifact_id, ...text } });
  if (draftId) {
    try {
      return { draftId: (await save(draftId, artifactId)).id, artifactId, other };
    } catch (e) {
      if (!isGone(e)) throw e;
    }
  }
  if (!artifactId) return { draftId: (await save()).id, other };
  // Servers before 0.3.2 replace the canvas's draft on the save below, so look for one first.
  const { drafts } = await client.call("drafts");
  const found = drafts.find((d) => d.artifact_id === artifactId);
  if (found) return { draftId: (await save()).id, other: { draftId: found.id, artifactId } };
  try {
    const out = await save(undefined, artifactId);
    return out.other_draft ? { draftId: out.id, other: { draftId: out.other_draft, artifactId } } : { draftId: out.id, artifactId };
  } catch (e) {
    if (!isGone(e)) throw e;
    return { draftId: (await save()).id };
  }
}

/** Puts the text in the canvas's own draft, over what is there, and drops the new canvas's draft that held it. */
export async function replaceOtherDraft(client: Client, place: DraftPlace, text: DraftText): Promise<DraftPlace> {
  if (!place.other) return saveDraft(client, place, text);
  const now = await saveDraft(client, place.other, text);
  // The text is safe by now; a draft that can't be dropped is only left over in the library.
  if (place.draftId) await discardDraft(client, place.draftId).catch(() => undefined);
  return now;
}

/** Discards a draft; one that is already gone counts as discarded. */
export async function discardDraft(client: Client, draftId: string): Promise<void> {
  try {
    await client.call("draft-discard", { params: { id: draftId } });
  } catch (e) {
    if (!isGone(e)) throw e;
  }
}
