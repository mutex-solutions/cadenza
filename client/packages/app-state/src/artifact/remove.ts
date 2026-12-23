// Deleting an artifact, with its copies when asked, and undoing it. The web and the phone say and do the same.
import { errorLine, type Client } from "@cadenza/app-transport";

export const DELETE_TEXT = {
  message:
    "It leaves your library, agents can't read it any more, and it's removed for good after 7 days. " +
    "What agents already downloaded stays on their computers. Copies you published or sent stay too, unless you remove them here or later in Settings → Sharing.",
  copies: "Also remove the copies",
  copiesHint: "If one can't be removed, the artifact isn't deleted.",
};

/** What Delete did: a message, and the undo when the server has one. The undo answers with the message to show next. */
export interface Deleted {
  message: string;
  undo?: () => Promise<string>;
}

/**
 * Deletes an artifact. The copies go first: one that can't be removed stops the delete, so the artifact is still there
 * to try again from. An older server doesn't say that it can undo, so there is no undo.
 */
export async function deleteArtifact(client: Client, id: string, title: string, withCopies: boolean): Promise<Deleted> {
  const copies = withCopies ? await removeCopies(client, id) : 0;
  const out = await client.call("artifact-delete", { params: { id } });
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

/** Removes every copy that isn't removed yet, and returns how many there were. */
async function removeCopies(client: Client, id: string): Promise<number> {
  const { copies } = await client.call("artifact-copies", { params: { id } });
  const left = copies.filter((c) => c.state !== "removed");
  for (const c of left) await client.call("copy-remove", { params: { id: c.id } });
  return left.length;
}
