/**
 * What only this browser has, and the row opens: new drawings the server never got, and words you wrote in somebody else's
 * note that it doesn't take any more.
 */
import { nameOf, shortAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { ReactNode } from "react";
import { useServices } from "../../app/services.tsx";
import { useClosedNotes, type ClosedNote } from "../../app/keptNotes.ts";
import { Link } from "../../app/router.tsx";
import { NewDrawingRow, useNewDrawings } from "./NewDrawingRow.tsx";
import { TitleLine } from "./RowText.tsx";
import { useUnansweredDrawings } from "./useUnansweredDrawings.ts";

/** Keep the note store out of the first load. When the list is otherwise empty, these rows replace the first-use prompt. */
export function ClosedNoteRows({ now, children }: { now: number; children?: ReactNode }) {
  const { source } = useServices();
  const notes = useClosedNotes(source?.id ?? "home");
  const drawings = useNewDrawings();
  useUnansweredDrawings();
  if (!notes.length && !drawings.length) return children ?? null;
  return (
    <ul className="group">
      {drawings.map((d) => (
        <NewDrawingRow key={d.name} drawing={d} now={now} />
      ))}
      {notes.map((note) => (
        <ClosedNoteRow key={note.artifactId} note={note} now={now} />
      ))}
    </ul>
  );
}

function ClosedNoteRow({ note, now }: { note: ClosedNote; now: number }) {
  const title = note.title.trim() || S.libraryLater.untitledCanvas;
  return (
    <li className="lrow">
      <Link to={`/a/${encodeURIComponent(note.artifactId)}/edit`} className="row" tabIndex={-1} aria-label={S.member.notSavedRow(title)}>
        <span className="rtx">
          <TitleLine when={shortAgo(note.at, now)}>{title}</TitleLine>
          <span className="what">{S.member.notSavedWhy(nameOf(note.owner))}</span>
        </span>
      </Link>
    </li>
  );
}
