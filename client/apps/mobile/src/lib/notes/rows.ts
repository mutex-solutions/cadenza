// The rows the library shows for writing that is not a canvas with a version yet: notes on this phone, and the
// drafts a source lists.
import type { DraftSummary } from "@cadenza/app-transport/api";
import { PHONE, type NoteRecord } from "./store";

export interface PhoneNoteRow {
  place: string;
  key: string;
  title: string;
  /** All its words, for the search. */
  text: string;
  updatedAt: number;
  /** Its first line as written: what a rename changes. */
  name: string;
  /** Words in somebody else's note that it doesn't take any more. */
  closed?: boolean;
  /** "This phone only", or what the note waits for. */
  line: string;
}

/** The app has the words until it closes; the phone does not. */
const NOT_KEPT = "Not saved · open it and try again";

const titleOf = (r: NoteRecord) =>
  r.text.title.trim() ||
  r.text.body
    .trim()
    .split("\n")[0]
    ?.replace(/^#+\s*/, "") ||
  "Untitled note";

/**
 * The notes only this phone has: those that live here, and those a source has not got yet. A note its source knows
 * as a canvas is in the library already, unless its owner closed it to you. Newest first.
 */
export function phoneNoteRows(
  byPlace: Record<string, readonly NoteRecord[]>,
  nameOf: (place: string) => string | undefined,
  /** Whether the phone refused the note's newest words. */
  unwritten: (place: string, key: string) => boolean = () => false,
): PhoneNoteRow[] {
  const rows: PhoneNoteRow[] = [];
  for (const [place, records] of Object.entries(byPlace)) {
    for (const r of records) {
      const lost = unwritten(place, r.key) && NOT_KEPT;
      if (place === PHONE)
        rows.push({
          place,
          key: r.key,
          title: titleOf(r),
          text: r.text.body,
          name: r.text.title.trim(),
          updatedAt: r.updatedAt,
          line: lost || "This phone only",
        });
      else if (r.unsent && (r.closed || !r.artifactId))
        rows.push({
          place,
          key: r.key,
          title: titleOf(r),
          text: r.text.body,
          name: r.text.title.trim(),
          ...(r.closed && { closed: true }),
          updatedAt: r.updatedAt,
          line:
            lost ||
            (r.closed === "view"
              ? "Saved on this phone · you can only view the note now"
              : r.closed
                ? "Saved on this phone · no longer shared with you"
                : `Saved on this phone · goes to ${nameOf(place) ?? "its source"}`),
        });
    }
  }
  return rows.sort((a, b) => b.updatedAt - a.updatedAt);
}

/**
 * The ids of the drafts that need no row of their own: the phone's row stands for the note, or it has become a canvas
 * and has that row. The list of drafts may be from before the note was sent.
 */
export function draftsWithRow(byPlace: Record<string, readonly NoteRecord[]>, rows: readonly PhoneNoteRow[]): Set<string> {
  const shown = new Set(rows.map((r) => r.key));
  const records = Object.values(byPlace).flat();
  return new Set(records.flatMap((r) => (r.draftId && (r.artifactId || shown.has(r.key)) ? [r.draftId] : [])));
}

export interface DraftRowWords {
  title: string;
  /** The line under the title; absent when the row has only the line with the lock. */
  kind?: string;
  label: string;
}

/**
 * The drafts of a source that get a row: text with no canvas behind it. On a source whose canvases save themselves
 * a note at rest has its canvas's row, and a new note this phone still holds unsent has the phone's row.
 */
export function shownDrafts<D extends { id?: string; artifact_id?: string }>(drafts: readonly D[], withRow: ReadonlySet<string>): D[] {
  return drafts.filter((d) => !d.artifact_id && !(d.id && withRow.has(d.id)));
}

/**
 * What a draft's row says. `notes`: the source saves canvases by itself, so nothing there is called a draft or
 * published. `place`: " in <source>" when there are several sources, else "".
 */
export function draftRowWords(draft: Pick<DraftSummary, "title" | "first_line">, notes: boolean, place = ""): DraftRowWords {
  if (notes) {
    const title = draft.title.trim() || draft.first_line || "Untitled note";
    return { title, kind: place ? `Note${place}` : undefined, label: `${title}, note${place}, only you` };
  }
  const title = draft.title.trim() || draft.first_line || "Untitled note";
  return { title, kind: `Draft${place} · not published`, label: `${title}, draft${place}, not published` };
}
