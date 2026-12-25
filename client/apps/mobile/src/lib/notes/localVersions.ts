// Earlier texts of a note that lives on this phone only, to go back to. They are kept when the person leaves the note
// and after five minutes without a change, never sent anywhere, and only the newest twenty stay.
import type { DraftText } from "@cadenza/app-state";
import type { NoteRecord } from "./store";

/** How many earlier texts a phone-only note keeps. */
const LOCAL_VERSIONS = 20;

const same = (a: DraftText, b: DraftText) =>
  a.title === b.title && a.body === b.body && a.files.length === b.files.length && a.files.every((f, i) => f.sha256 === b.files[i]?.sha256);

/** The note with its text kept as a version; the same record when the newest version already holds this text. */
export function keepVersion(record: NoteRecord, now: number): NoteRecord {
  const versions = record.versions ?? [];
  const last = versions.at(-1);
  if (last && same(last.text, record.text)) return record;
  if (!last && !record.text.title.trim() && !record.text.body.trim() && !record.text.files.length) return record;
  return { ...record, versions: [...versions, { at: now, text: record.text }].slice(-LOCAL_VERSIONS) };
}
