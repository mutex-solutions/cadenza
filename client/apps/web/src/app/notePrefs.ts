// What Settings and the note page share, kept in this browser: how a new note starts, Vim keys in the editor, and
// whether the line about agents reading along was seen. Apart from prefs.ts, which loads with the app.
import { makePref } from "./prefs.ts";

const bool = (raw: string) => raw === "1" || raw === "0";

/** "level": a new note follows the access level. "owner": it starts Hidden and Only you. */
export const notesStartPref = makePref<"level" | "owner">("cadenza.notes.start", "level", (r) => r === "level" || r === "owner");

export const notesVimPref = makePref<boolean>("cadenza.notes.vim", false, bool);

/** "Your agents can read notes while you write them" was answered. */
export const everythingSeenPref = makePref<boolean>("cadenza.notes.everything-seen", false, bool);
