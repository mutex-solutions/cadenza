// Deleting an artifact, with its copies when asked, and undoing it. The web and the phone say and do the same.
import { errorLine, type Client } from "@cadenza/app-transport";

export const restoreDays = 7;

export const DELETE_TEXT = {
  message:
    `It's removed from your library and agents can no longer read it. After ${restoreDays} days it's deleted for good. ` +
    "What agents already downloaded stays on their computers. Copies you published or sent stay too, unless you remove them here or later in Settings → Sharing.",
  /** For a server that can't remove the copies with the artifact. */
  messageOnly:
    `It's removed from your library and agents can no longer read it. After ${restoreDays} days it's deleted for good. ` +
    "What agents already downloaded stays on their computers. Copies you published or sent stay too, unless you remove them in Settings → Sharing.",
  copies: "Also remove the copies",
  copiesHint: "If one can't be removed, the artifact isn't deleted.",
  /** The sentence when people or share links are in it: Undo can't bring those back. */
  peopleAndLinks: "People lose access and share links stop working. Undo won't bring those back.",
};

/** The message Delete shows, with the people-and-links sentence only when there are any. */
export function deleteMessage(canRemoveCopies: boolean | undefined, people: number, links: number): string {
  const base = canRemoveCopies === false ? DELETE_TEXT.messageOnly : DELETE_TEXT.message;
  return people > 0 || links > 0 ? `${base} ${DELETE_TEXT.peopleAndLinks}` : base;
}

/** What Delete did: a message, and the undo when the server has one. The undo answers with the message to show next. */
export interface Deleted {
  message: string;
  undo?: () => Promise<string>;
}

/**
 * Deletes an artifact. With its copies it is one call: only the server knows every copy, also one made meanwhile, and
 * it deletes nothing while a copy is left. An older server doesn't say that it can undo, so there is no undo.
 */
export async function deleteArtifact(client: Client, id: string, title: string, withCopies: boolean): Promise<Deleted> {
  const out = withCopies
    ? await client.call("artifact-delete-copies", { params: { id } })
    : await client.call("artifact-delete", { params: { id } });
  const copies = out && "copies_removed" in out ? out.copies_removed : 0;
  const name = `“${title || "Untitled"}”`;
  const message = withCopies ? `Deleted ${name} and its copies` : `Deleted ${name}. Copies elsewhere stay.`;
  if (!out?.restore_days) return { message };
  return {
    message,
    undo: async () => {
      await client.call("artifact-restore", { params: { id } });
      return copies ? `${name} is back. Its removed copies stay removed.` : `${name} is back`;
    },
  };
}

/** Says what Delete did and offers Undo. An undo that fails says why and can be tried again. */
export function showDeleted(d: Deleted, toast: (text: string, undo?: () => void) => void, changed: () => void): void {
  const { undo } = d;
  if (!undo) return toast(d.message);
  const run = () =>
    void undo().then(
      (message) => {
        toast(message);
        changed();
      },
      (e: unknown) => toast(errorLine(e), run),
    );
  toast(d.message, run);
}
