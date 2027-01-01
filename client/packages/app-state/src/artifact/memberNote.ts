// Writing in somebody else's note, on the web and the phone. There is no draft: every save is a version under the
// name of who wrote it, made from the version it says. So it goes after a longer pause and on leaving.
import { PlainError, type Client } from "@cadenza/app-transport";
import type { Author, PostView, ThreadView } from "@cadenza/app-transport/api";
import { askServerHas } from "../serverFeatures.ts";
import { whoIsIn } from "../sharing/originals.ts";
import { nameOf } from "../sharing/theirRow.ts";
import { isGone, latestOf, madeUpId, type DraftText } from "./draftTexts.ts";

/** Whose note it is. */
export type NoteOwner = Pick<Author, "handle" | "name">;

/** How long nothing is typed before the text goes: each save is a version others see. */
export const MEMBER_SAVE_AFTER_MS = 20_000;

/** A temporary wait, not a failure: the apps send the words themselves. */
export const noteWaiting = (owner: NoteOwner) => `${nameOf(owner)} is editing now. Your changes will be sent automatically.`;

/** The note doesn't open any more. The text is not made into a note of one's own: it stays on the device. */
export class NoteClosed extends PlainError {
  constructor(
    owner: NoteOwner,
    readonly viewOnly = false,
  ) {
    super(
      viewOnly
        ? `You can only view this. ${nameOf(owner)} can let you edit it.`
        : `${nameOf(owner)} no longer shares this with you. Your text is still here to copy.`,
    );
    this.name = "NoteClosed";
  }
}

/** Whose note it is when it is somebody else's; nothing for your own. Fails where you can only read it. */
export async function noteOwner(client: Pick<Client, "call">, id: string): Promise<NoteOwner | undefined> {
  if (!(await askServerHas(client, "share"))) return undefined;
  const { member } = await whoIsIn(client, id);
  if (member && member.role !== "edit") throw new NoteClosed(member.owner, true);
  return member?.owner;
}

/** A saved hold says whose note it was, not whether you may still edit it. */
export async function checkNoteAccess(client: Client, id: string, owner: NoteOwner): Promise<void> {
  try {
    await noteOwner(client, id);
  } catch (e) {
    if (isGone(e)) throw new NoteClosed(owner);
    throw e;
  }
}

/** A denied save looks like a missing note even when reading is still allowed. */
export async function refusedNote(client: Client, id: string, owner: NoteOwner): Promise<never> {
  // The save was already denied. This second call only tells us which explanation to show.
  try {
    await checkNoteAccess(client, id, owner);
  } catch (e) {
    if (e instanceof NoteClosed) throw e;
  }
  throw new NoteClosed(owner);
}

/** Saves the text as the note's next version and gives its number. The note keeps its title, and files are all it has then. */
export async function saveAsMember(
  client: Pick<Client, "call">,
  id: string,
  text: DraftText,
  version: number,
  saveId: string,
  written: { written_on?: number } = {},
): Promise<number> {
  const { body, files } = text;
  const out = await client.call("note-save", {
    params: { id },
    body: { base_version: version, body, files, save_id: saveId, ...written },
    keepalive: true,
  });
  return out.version;
}

/** Only one save can land on this base. Its receipt survives a lost answer and a later put-back. */
export function arrivedSave(view: ThreadView, base: number, saveId: string): DraftText | undefined {
  const post = view.posts.find((p) => p.seq === base + 1 && p.save_id === saveId);
  return post && latestOf({ ...view, posts: [post] }).text;
}

/** As long as a made-up id, which the first save has. */
const startOf = (saveId?: string) => saveId?.slice(0, 28);

/** The id of a hold's next save. All of one hold begin alike, also when another went on from what it had stored. */
export const nextSaveId = (saveId: string, random: (bytes: number) => Uint8Array): string =>
  `${startOf(saveId)}-${madeUpId(random).slice(2)}`;

/** Whether one hold sent both. Only who wrote them reads the ids. */
export const sameHold = (a: PostView, b: PostView): boolean => !!a.save_id && startOf(a.save_id) === startOf(b.save_id);
