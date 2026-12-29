// Deleting a draft that is to leave nothing behind, and what the server says is left of it.
import type { Client } from "@cadenza/app-transport";
import { hasKind, isGone } from "./draftTexts.ts";

/** "something": a version, or a text somebody else wrote. "unknown": nobody can say. */
export type Left = "nothing" | "something" | "unknown";

/** What is gone already may have been a canvas before, or be another account's. */
const goneIsUnknown = (e: unknown) => (isGone(e) ? { left: "unknown" as const } : Promise.reject(e as Error));

/** Whether a canvas is left, by reading it. */
export const canvasLeft = (read: Promise<unknown>): Promise<{ left: Left }> => read.then(() => ({ left: "something" }), goneIsUnknown);

const discard = (client: Client, id: string, revision: number) => client.call("draft-discard", { params: { id }, query: { revision } });

/** Deletes the draft while it has this revision; one that is gone already is fine. Gives the canvas it had become, which stays. */
export async function dropDraft(client: Client, id: string, revision: number): Promise<string | undefined> {
  try {
    return (await discard(client, id, revision)).artifact_id || undefined;
  } catch (e) {
    if (!isGone(e)) throw e;
    return undefined;
  }
}

/** The same, and says what is left. canvas: the one that stays, with its versions. */
export async function discardDraft(client: Client, id: string, revision: number): Promise<{ left: Left; canvas?: string }> {
  try {
    const { artifact_id: canvas } = await discard(client, id, revision);
    // A server before 0.3.8 doesn't say.
    if (canvas === undefined) return { left: "unknown" };
    return canvas ? { left: "something", canvas } : { left: "nothing" };
  } catch (e) {
    return hasKind(e, "conflict") ? { left: "something" } : goneIsUnknown(e);
  }
}
