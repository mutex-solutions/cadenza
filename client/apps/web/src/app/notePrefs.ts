// What Settings and the note page share, kept in this browser: how a new note starts, Vim keys in the editor, and
// whether the line about agents reading along was seen. Apart from prefs.ts, which loads with the app.
import { read } from "./kept.ts";
import { makePref } from "./prefs.ts";

const bool = (raw: string) => raw === "1" || raw === "0";

const START = "cadenza.notes.start";
export const NOTES_STAMPS = "cadenza.settings-sync.notes";

/**
 * Before 0.3.16 "level" was the default, and a choice of it that came by sync was not written down here: only its
 * stamp says that somebody made it.
 */
function choseLevel(): boolean {
  try {
    const stamps = JSON.parse(read(NOTES_STAMPS) ?? "{}") as { notes_start?: number };
    return !!stamps.notes_start;
  } catch {
    return false;
  }
}

/** "owner": a new note is Only you and hidden from agents until you allow it. "level": it follows the access level, so agents see its title. */
export const notesStartPref = makePref<"level" | "owner">(START, choseLevel() ? "level" : "owner", (r) => r === "level" || r === "owner");

/** Writes a synced choice down, also one that is the default: a stamp without it is read as "level" (choseLevel). */
export function keepNotesStart(stamps: { notes_start?: number }): void {
  if (stamps.notes_start && read(START) === null) notesStartPref.set(notesStartPref.get());
}

/** Who can read a new drawing or page from the moment it exists. Said both ways: a server decides for an app that says nothing. */
export const newNoteAudience = () =>
  notesStartPref.get() === "owner" ? { rule: "owner", hidden: true } : { rule: "follow", hidden: false };

export const notesVimPref = makePref<boolean>("cadenza.notes.vim", false, bool);

/** "Your agents can read notes while you write them" was answered. */
export const everythingSeenPref = makePref<boolean>("cadenza.notes.everything-seen", false, bool);
