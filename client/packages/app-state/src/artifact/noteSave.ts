// The owner's note goes into a live draft first. Leaving the editor asks the server to keep that draft as a version.
import type { Client } from "@cadenza/app-transport";
import { sameText, type DraftText } from "./draftTexts.ts";
import type { NoteHoldState } from "./noteHoldState.ts";

/** The owner's live draft. A title nobody touched here follows a rename on the server. */
export async function saveLiveDraft(client: Client, state: NoteHoldState, text: DraftText) {
  const { draftId, artifactId, base, newId, revision, baseVersion, onlyYou } = state;
  const out = await client.call("draft-save", {
    body: {
      ...(draftId ? { id: draftId } : { new_id: newId, artifact_id: artifactId }),
      ...text,
      revision,
      base_version: baseVersion,
      live: true,
      ...(!draftId && artifactId && base.title && { base_title: base.title }),
      ...(!draftId && !artifactId && onlyYou !== undefined && { only_you: onlyYou }),
    },
    keepalive: true,
  });
  const renamed = !draftId && artifactId && out.title && text.title === base.title;
  return { out, saved: renamed ? { ...text, title: out.title ?? text.title } : text };
}

export async function keepLiveDraft(client: Client, id: string, revision: number) {
  try {
    return await client.call("draft-publish", { params: { id }, query: { revision, keep: true }, keepalive: true });
  } catch {
    // Kept after five quiet minutes all the same.
    return undefined;
  }
}

type Tries = Pick<NoteHoldState, "unanswered" | "unansweredFirst">;

/** The saves without an answer once `text` goes out too. */
export function trying({ unanswered: last, unansweredFirst: first }: Tries, text: DraftText): Tries {
  return { unanswered: text, unansweredFirst: first ?? (last && !sameText(last, text) ? last : undefined) };
}
