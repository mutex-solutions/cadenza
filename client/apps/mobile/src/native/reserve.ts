// Space the app keeps for words typed on a phone that is full: one file for the whole app that holds nothing. It is
// given back when a write finds no room, so that the newest words are kept, and made again once there is room.
import { File, Paths } from "expo-file-system";

const ROOM = 256 * 1024;

/** Beside the places' folders of notes, in none of them: leaving a source doesn't take it. */
const reserve = () => new File(Paths.document, "notes", "reserve");

/** Leaves room for more writes after filling it. */
export function makeReserve(): void {
  try {
    const file = reserve();
    if ((file.exists && file.size === ROOM) || !(Paths.availableDiskSpace > 4 * ROOM)) return;
    file.create({ intermediates: true, overwrite: true });
    try {
      file.writeSync(" ".repeat(ROOM));
    } catch {
      file.delete();
    }
  } catch {
    // A reserve is optional: without one a write that finds no room fails as it always did.
  }
}

export function giveReserveBack(): void {
  const file = reserve();
  if (file.exists) file.delete();
}

/** Whether a write failed because the phone is full. Ask before anything is cleared away after it. */
export function outOfSpace(e: unknown): boolean {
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
