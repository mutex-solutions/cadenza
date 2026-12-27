import { useEffect, useMemo, useState } from "react";
import { useShell } from "../../app/shell";
import { placesOf } from "../../lib/newPlace";
import { draftsWithRow, phoneNoteRows, type PhoneNoteRow } from "../../lib/notes/rows";
import { PHONE, type NoteRecord } from "../../lib/notes/store";
import { notes } from "./notes";

/**
 * The notes only this phone has, as rows for the library, and the ids of the drafts that have a row already.
 * Read again whenever a note's file changes.
 */
export function usePhoneNotes(): { rows: PhoneNoteRow[]; withRow: ReadonlySet<string> } {
  const { sources } = useShell();
  const ids = placesOf(sources)
    .map((s) => s.id)
    .join("\n");
  const [byPlace, setByPlace] = useState<Record<string, NoteRecord[]>>({});
  useEffect(() => {
    let live = true;
    const places = [PHONE, ...ids.split("\n").filter(Boolean)];
    const read = () =>
      void Promise.all(places.map(async (p) => [p, await notes.of(p).list()] as const)).then(
        (all) => live && setByPlace(Object.fromEntries(all)),
        () => undefined,
      );
    read();
    const stops = places.map((p) => notes.of(p).subscribe(read));
    return () => {
      live = false;
      for (const stop of stops) stop();
    };
  }, [ids]);
  return useMemo(() => {
    const rows = phoneNoteRows(
      byPlace,
      (place) => sources.conns[place]?.source.name,
      (place, key) => notes.of(place).unwritten(key),
    );
    return { rows, withRow: draftsWithRow(byPlace, rows) };
  }, [byPlace, sources.conns]);
}
