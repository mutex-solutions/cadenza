// The files attached on this phone: what goes up for each sign-in, and where its files are kept until they are sent.
import { Attaching, sharpChoice, type AttachPlace, type PickedFile, type WordsStore } from "@cadenza/app-state";
import { uploadFiles, type Client, PlainError } from "@cadenza/app-transport";
import { unsent } from "../../../lib/unsent";
import { readFiles } from "../../../native/files";
import { heldFiles } from "../../../native/heldFiles";
import type { PendingFile } from "../../upload/uploads";

/** Goes on while a sheet is closed or another screen is open. Each sign-in has its own client. */
const running = new WeakMap<object, Attaching<PendingFile>>();

export function attachingOf(client: Client, sourceId: string): Attaching<PendingFile> {
  const known = running.get(client);
  if (known) return known;
  const mark = unsent.mark(sourceId);
  const all = new Attaching<PendingFile>({
    async send(source, _, how) {
      const items = await readFiles([source], sharpChoice(client));
      const [ref] = await uploadFiles(client, items, how);
      if (!ref) throw new PlainError(`${source.name} didn't upload.`);
      return ref;
    },
    async hold(source, file) {
      const held = await heldFiles.hold(sourceId, source, file);
      // Signed out meanwhile: nothing of it stays.
      if (unsent.mark(sourceId) !== mark) heldFiles.drop(sourceId, file);
      return held;
    },
    restore: (file) => (unsent.mark(sourceId) === mark ? heldFiles.find(sourceId, file) : undefined),
    drop: (file) => heldFiles.drop(sourceId, file),
  });
  running.set(client, all);
  return all;
}

/** A photo is checked, and found again after a restart, by being an image, whatever the phone calls its type. */
export function asPicked(f: PendingFile): PickedFile<PendingFile> {
  const type = f.photo && !f.type.startsWith("image/") ? "image/jpeg" : f.type;
  // A picker that doesn't know the size: the file is read whole before it goes up.
  return { name: f.name, size: f.size ?? 1, type, source: f };
}

/** The files of the words kept under a key. */
export function wordsPlace(store: WordsStore, key: string): AttachPlace {
  return {
    read: () => store.read(key).files,
    // With another file it is another comment: that the last one arrived doesn't take these words.
    keep: (files, changed) => store.keep(key, { ...store.read(key), files, ...(changed ? { sending: undefined, failed: undefined } : {}) }),
  };
}
