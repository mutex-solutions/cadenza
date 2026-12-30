// The folders of note files on the phone (lib/notes/store.ts). They live in the app's documents folder, which the
// system never clears by itself: text that was not sent yet, and notes that live on this phone only, must stay.
import { Directory, File, Paths } from "expo-file-system";
import { orSay } from "@cadenza/app-transport";
import type { NoteDisk } from "../lib/notes/store";
import { shortHash } from "../lib/shortHash";

const PART = ".part";
/** The number keeps two ids apart that read the same as a folder name. */
const folderOf = (place: string) => place.replace(/[^A-Za-z0-9._-]/g, "_") + "-" + shortHash(place);

// One file for the whole app, outside every place. Leave room for more writes after filling it.
const ROOM = 256 * 1024;
function reserve(file: File) {
  try {
    if ((file.exists && file.size === ROOM) || !(Paths.availableDiskSpace > 4 * ROOM)) return;
    file.create({ intermediates: true, overwrite: true });
    try {
      file.writeSync(" ".repeat(ROOM));
    } catch {
      file.delete();
    }
  } catch {
    // A reserve is optional. A failure here must not hide a note or fail its save.
  }
}

function outOfSpace(e: unknown) {
  return (
    (e as { code?: string } | null)?.code === "ENOSPC" ||
    /\bENOSPC\b|no space left on device|NSCocoaErrorDomain Code=640\b/i.test(String(e))
  );
}

export function noteDisk(place: string): NoteDisk {
  const spare = new File(Paths.document, "notes", "reserve");
  const dir = new Directory(Paths.document, "notes", folderOf(place));
  const file = (name: string) => new File(dir, name);
  // A write is: the whole text under "<name>.part", the old file away, the part renamed. Stopped between the last
  // two, the part is whole and the only copy: it takes the name. Stopped earlier, the old file is still there.
  const finish = (name: string) => {
    const part = file(name + PART);
    if (part.exists && !file(name).exists) part.rename(name);
  };
  async function save(name: string, text: string) {
    if (!dir.exists) dir.create({ intermediates: true, idempotent: true });
    finish(name);
    const part = file(name + PART);
    if (part.exists) part.delete();
    try {
      await part.write(text);
    } catch (e) {
      // A short write isn't a whole file for finish to recover.
      if (part.exists) part.delete();
      throw e;
    }
    const dest = file(name);
    if (dest.exists) dest.delete();
    part.rename(name);
  }
  return {
    async read(name) {
      finish(name);
      const f = file(name);
      return f.exists ? f.text() : undefined;
    },
    async write(name, text) {
      await orSay("Couldn't save on this phone. Free up some space and try again.", async () => {
        try {
          await save(name, text);
        } catch (e) {
          if (outOfSpace(e) && spare.exists) {
            spare.delete();
            await save(name, text);
          }
          // Keep the warning even if the emergency copy worked.
          throw e;
        }
        reserve(spare);
      });
    },
    async remove(name) {
      const part = file(name + PART);
      if (part.exists) part.delete();
      const f = file(name);
      if (f.exists) f.delete();
    },
    async list() {
      reserve(spare);
      if (!dir.exists) return [];
      for (const e of dir.list()) if (e instanceof File && e.name.endsWith(PART)) finish(e.name.slice(0, -PART.length));
      return dir
        .list()
        .filter((e): e is File => e instanceof File)
        .map((f) => ({ name: f.name }));
    },
    async clear() {
      if (dir.exists) dir.delete();
    },
  };
}
