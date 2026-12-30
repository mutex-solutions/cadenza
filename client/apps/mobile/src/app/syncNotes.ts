// Notes on this phone and what the sync source has for them.
import { stampChanges, stampMeanwhile, syncCategory, type Stamps, type Values, type JoinMode } from "@cadenza/app-state";
import { notePrefs } from "../native/notePrefs";
import type { SourceConn } from "./connections";

interface Kept {
  notes?: Stamps;
  notesSeen?: Values;
  joins?: { notes?: JoinMode };
}

/** The choices about notes as synced values; the web uses the same names. */
export const noteValues = async (): Promise<Values> => ({
  notes_start: await notePrefs.start(),
  everything_seen: await notePrefs.flag("notesNoticeSeen"),
});

/** An edit since the last sync may also come from a previous run of the app. */
export async function syncNotes(
  c: SourceConn,
  k: Kept,
  wanted: () => Kept | undefined,
): Promise<Pick<Kept, "notes" | "notesSeen"> | undefined> {
  const local = await noteValues();
  const forgotten = await notePrefs.forgotten();
  // The person left this phone and is back: their account's choices win, and what is here now is no change to send.
  if (forgotten) k = { ...k, notes: {}, notesSeen: undefined };
  // Nobody chose how notes start: the default may be another than the last sync saw, and that is no change to send.
  const seen = k.notesSeen && ((await notePrefs.chosenStart()) ? k.notesSeen : { ...k.notesSeen, notes_start: local.notes_start });
  const stamps = seen ? stampChanges(seen, local, k.notes ?? {}, Date.now()) : (k.notes ?? {});
  let here = local;
  let revision = k.notes;
  const latest = async () => {
    revision = wanted()?.notes;
    here = await noteValues();
    // Left while the source answered: what is here now is nobody's choice.
    if (!forgotten && (await notePrefs.forgotten())) return undefined;
    const now = wanted();
    if (!now || now.notes !== revision) return undefined;
    // After a return only what is chosen since counts, not what sync had kept.
    const noted = forgotten ? { stamps: {} } : { stamps: now.notes ?? {}, seen: now.notesSeen };
    return stampMeanwhile(k.notes ?? {}, { local, stamps }, noted, here, Date.now());
  };
  const r = await syncCategory(c.client, "notes", { local, stamps, by: "phone", join: k.joins?.notes, latest });
  if (!r || !wanted() || wanted()?.notes !== revision) return undefined;
  // Not what is here afterwards: a choice made while this is written down must still be found new.
  const notesSeen = { ...here };
  const { notes_start: start, everything_seen: noticeSeen } = r.apply;
  if (start === "owner" || start === "level") {
    notesSeen.notes_start = start;
    await notePrefs.setStart(start, true);
  } else if (forgotten || r.stamps.notes_start) await notePrefs.setStart(here.notes_start === "level" ? "level" : "owner", true);
  if (wanted()?.notes !== revision) return undefined;
  if (typeof noticeSeen === "boolean") {
    notesSeen.everything_seen = noticeSeen;
    await notePrefs.setFlag("notesNoticeSeen", noticeSeen, true);
  }
  return wanted()?.notes === revision ? { notes: r.stamps, notesSeen } : undefined;
}
