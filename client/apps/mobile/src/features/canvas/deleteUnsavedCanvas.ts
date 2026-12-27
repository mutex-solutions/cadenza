import { DraftConflict, draftKey, draftRowText, isRefused, type Deleted } from "@cadenza/app-state";
import { PlainError, type Client } from "@cadenza/app-transport";
import { unsavedCanvases } from "./unsavedCanvases";

/**
 * Deletes the text a row stands for: all this phone has of that draft with the draft itself, or the newest text of a
 * canvas that was never saved. A text whose save is under way stays. The undo keeps it here again, to be saved as a new one.
 */
export async function deleteUnsavedCanvas(source: string, client: Client, draft: string | undefined, title: string): Promise<Deleted> {
  const owner = unsavedCanvases.owner(source);
  const all = unsavedCanvases.waiting(owner, client).filter((k) => k.key === draftKey(draft, undefined));
  // Texts that were never saved are of one canvas each; the row shows the newest.
  const texts = draft ? all : all.slice(-1);
  const last = texts.at(-1);
  if (!last || texts.some((k) => k.saving)) throw new PlainError("This note is being saved. Try again in a moment.");
  const keep = (key: string) => texts.forEach((k) => unsavedCanvases.keep(owner, key, { ...k.draft, error: undefined }));
  // Out first, so that nothing saves it while its draft goes.
  for (const { slot } of texts) unsavedCanvases.done(owner, slot);
  try {
    await last.draft.hold.discard();
  } catch (e) {
    // A source that is away may have a text only when an answer got lost: nothing known is left there.
    if (draft || e instanceof DraftConflict || isRefused(e)) {
      keep(last.key);
      throw e instanceof DraftConflict ? new PlainError(draftRowText.written) : e;
    }
  }
  return {
    message: `Deleted “${title}”`,
    undo: async () => {
      if (!unsavedCanvases.isHere(owner)) throw new PlainError("You signed out of this source, so the text can't come back.");
      keep(draftKey(undefined, undefined));
      return `“${title}” is back`;
    },
  };
}
