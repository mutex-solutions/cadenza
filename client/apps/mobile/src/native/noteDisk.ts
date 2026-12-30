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
function ensureFolder(dir: Directory) {
  if (!dir.exists) dir.create({ intermediates: true, idempotent: true });
}

function reserve(file: File, dir: Directory) {
  try {
    // Prepare even a new source while there is room, though another may have filled the reserve.
    ensureFolder(dir);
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
  if (
    (e as { code?: string } | null)?.code === "ENOSPC" ||
    /\bENOSPC\b|no space left on device|NSCocoaErrorDomain Code=640\b/i.test(String(e))
  )
    return true;
  // The phone can report just a failed operation, without the reason.
  try {
    const free = Paths.availableDiskSpace;
    return Number.isFinite(free) && free >= 0 && free < ROOM;
  } catch {
    return false;
  }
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
  async function save(name: string, text: string, emergency = false): Promise<void> {
    let writing: File | undefined;
    try {
      ensureFolder(dir);
      finish(name);
      const part = file(name + PART);
      if (part.exists) part.delete();
      writing = part;
      await part.write(text);
      writing = undefined;
      const dest = file(name);
      if (dest.exists) dest.delete();
      part.rename(name);
    } catch (e) {
      // Check before removing a short write frees space. Only whole parts are safe for finish.
      const full = !emergency && outOfSpace(e);
      if (writing?.exists) writing.delete();
      if (full && spare.exists) {
        spare.delete();
        await save(name, text, true);
      }
      // Keep the warning even if the emergency copy worked.
      throw e;
    }
  }
  return {
    async read(name) {
      finish(name);
      const f = file(name);
      return f.exists ? f.text() : undefined;
    },
    async write(name, text) {
      await orSay("Couldn't save on this phone. Free up some space and try again.", async () => {
        await save(name, text);
        reserve(spare, dir);
      });
    },
    async remove(name) {
      const part = file(name + PART);
      if (part.exists) part.delete();
      const f = file(name);
      if (f.exists) f.delete();
    },
    async list() {
      reserve(spare, dir);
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
