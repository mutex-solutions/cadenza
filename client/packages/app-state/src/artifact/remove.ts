// Deleting an artifact, with its copies when asked, and undoing it. The web and the phone say and do the same.
import { errorLine, type Client } from "@cadenza/app-transport";
import { serverHas } from "../serverFeatures.ts";

export const DELETE_TEXT = {
  message:
    "It leaves your library, agents can't read it any more, and it's removed for good after 7 days. " +
    "What agents already downloaded stays on their computers. Copies you published or sent stay too, unless you remove them here or later in Settings → Sharing.",
  /** For a server that can't remove the copies with the artifact. */
  messageOnly:
    "It leaves your library, agents can't read it any more, and it's removed for good after 7 days. " +
    "What agents already downloaded stays on their computers. Copies you published or sent stay too, unless you remove them in Settings → Sharing.",
  copies: "Also remove the copies",
  copiesHint: "If one can't be removed, the artifact isn't deleted.",
};

/** What Delete did: a message, and the undo when the server has one. The undo answers with the message to show next. */
export interface Deleted {
  message: string;
  undo?: () => Promise<string>;
}

/** Whether the server can remove an artifact's copies with it. */
export const canDeleteCopies = (client: Client): Promise<boolean> => serverHas(client, "delete-with-copies");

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
