// The bytes of files attached to words that were not sent yet. They are in the cache, out of device backups, in a folder
// of their own: they stay and go with the words, also when a sign-in ends and the source's other kept files are deleted.
import { Directory, File, Paths } from "expo-file-system";
import type { KeptFile } from "@cadenza/app-state";
import type { PendingFile } from "../features/upload/uploads";
import { folderOf } from "./disk";

const dirOf = (sourceId: string) => new Directory(Paths.cache, "attached", folderOf(sourceId));

/** Named by its id: two files can have one name. Its ending stays, which the phone's tools go by. */
function fileOf(sourceId: string, { id, name }: KeptFile): File {
  const ext = /\.[A-Za-z0-9]{1,8}$/.exec(name)?.[0] ?? "";
  return new File(dirOf(sourceId), `${id.replace(/[^A-Za-z0-9_-]/g, "_")}${ext}`);
}

export const heldFiles = {
  /** Keeps a picked file until its words are sent; what the picker put in the cache moves there. */
  async hold(sourceId: string, source: PendingFile, file: KeptFile): Promise<PendingFile> {
    const to = fileOf(sourceId, file);
    if (source.uri === to.uri) return source;
    const dir = dirOf(sourceId);
    if (!dir.exists) dir.create({ intermediates: true, idempotent: true });
    if (to.exists) to.delete();
    const from = new File(source.uri);
    if (source.uri.startsWith(Paths.cache.uri)) await from.move(to);
    else await from.copy(to);
    return { ...source, uri: fileOf(sourceId, file).uri };
  },

  /** One held before the app closed; nothing when the phone has cleared it. */
  find(sourceId: string, file: KeptFile): PendingFile | undefined {
    const { exists, uri } = fileOf(sourceId, file);
    if (!exists) return undefined;
    return { uri, name: file.name, type: file.type, size: file.size, ...(file.type.startsWith("image/") ? { photo: true } : {}) };
  },

  drop(sourceId: string, file: KeptFile): void {
    const f = fileOf(sourceId, file);
    if (f.exists) f.delete();
  },

  /** Deletes all of a source: the person left it, and their words went. */
  forget(sourceId: string): void {
    const dir = dirOf(sourceId);
    if (dir.exists) dir.delete();
  },

  /** Deletes the ones no words name any more: the app closed before it could. */
  sweep(sourceId: string, named: (id: string) => boolean): void {
    const dir = dirOf(sourceId);
    if (!dir.exists) return;
    for (const f of dir.list()) if (f instanceof File && !named(f.name.replace(/\.[^.]*$/, ""))) f.delete();
  },
};
