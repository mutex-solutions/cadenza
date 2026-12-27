// What the menu of a draft's row does on the web and the phone: rename and delete a new canvas that has no version yet.
// Both go by the draft as the person saw it in the list: one written in since, on any device, is left alone.
import { PlainError, type Client } from "@cadenza/app-transport";
import type { Draft } from "@cadenza/app-transport/api";
import { discardDraft } from "./discardDraft.ts";
import { hasKind, madeUpId } from "./draftTexts.ts";
import type { Deleted } from "./remove.ts";

/** A row, as the list gave it. */
export interface DraftRow {
  id: string;
  title: string;
  updated_at: number;
}

export const draftRowText = {
  deleteTitle: (title: string) => `Delete “${title}”?`,
  deleteMessage: "This deletes it from all your devices, with its text and files. No one else has it.",
  written: "This note was just edited, so it wasn't deleted. Check it, then try again.",
  published: "This note is already in your library. Use its menu there.",
} as const;

async function asListed(client: Client, row: DraftRow): Promise<Draft> {
  const draft = await client.call("draft", { params: { id: row.id } });
  if (draft.artifact_id) throw new PlainError(draftRowText.published);
  if (draft.updated_at !== row.updated_at) throw new PlainError(draftRowText.written);
  return draft;
}

/** What only a source that saves canvases by itself is told: an older one doesn't know it. */
const asLive = (d: Draft) => (d.live ? { live: true, base_version: d.base_version ?? 0 } : {});

/** Gives the draft a new name. The undo puts the one before back, unless somebody wrote in it since. */
export async function renameDraft(client: Client, row: DraftRow, title: string): Promise<DraftRow> {
  const d = await asListed(client, row);
  const { id, body, files, revision } = d;
  try {
    const out = await client.call("draft-save", { body: { id, title, body, files, revision, ...asLive(d) } });
    return { id, title, updated_at: out.updated_at };
  } catch (e) {
    throw hasKind(e, "conflict") ? new PlainError(draftRowText.written) : e;
  }
}

/**
 * Deletes the draft. The undo saves its text as a new one: who could read it later isn't known any more, so it comes
 * back for the person only.
 */
export async function deleteDraft(client: Client, row: DraftRow, random?: (bytes: number) => Uint8Array): Promise<Deleted> {
  const d = await asListed(client, row);
  const { left, canvas } = await discardDraft(client, d.id, d.revision);
  if (left === "something") throw new PlainError(canvas ? draftRowText.published : draftRowText.written);
  const name = `“${row.title}”`;
  // One name for every try, so a second one after a lost answer can't make two.
  const new_id = madeUpId(random ?? ((n) => globalThis.crypto.getRandomValues(new Uint8Array(n))));
  return {
    message: `Deleted ${name}`,
    undo: async () => {
      const { title, body, files } = d;
      const live = d.live ? { live: true, base_version: 0, only_you: true } : {};
      await client.call("draft-save", { body: { new_id, title, body, files, revision: 0, ...live } }).catch((e: unknown) => {
        // An earlier try of this undo arrived.
        if (!hasKind(e, "conflict")) throw e;
      });
      return d.live ? `${name} is back, for only you` : `${name} is back`;
    },
  };
}
