/** Words you wrote in somebody else's note that it doesn't take any more: only this browser has them, and the row opens them. */
import { nameOf, shortAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { ReactNode } from "react";
import { useServices } from "../../app/services.tsx";
import { useClosedNotes, type ClosedNote } from "../../app/keptNotes.ts";
import { Link } from "../../app/router.tsx";

/** Keep the note store out of the first load. When the list is otherwise empty, these rows replace the first-use prompt. */
export function ClosedNoteRows({ now, children }: { now: number; children?: ReactNode }) {
  const { source } = useServices();
  const notes = useClosedNotes(source?.id ?? "home");
  if (!notes.length) return children ?? null;
  return (
    <ul className="group">
      {notes.map((note) => (
        <ClosedNoteRow key={note.artifactId} note={note} now={now} />
      ))}
    </ul>
  );
}

function ClosedNoteRow({ note, now }: { note: ClosedNote; now: number }) {
  const title = note.title.trim() || S.library.untitledCanvas;
  return (
    <li className="lrow">
      <Link to={`/a/${encodeURIComponent(note.artifactId)}/edit`} className="row" tabIndex={-1} aria-label={S.member.notSavedRow(title)}>
        <span className="rtx">
          <span className="ttl">{title}</span>
          <span className="what">{S.member.notSavedWhy(nameOf(note.owner))}</span>
          <span className="meta" aria-hidden="true">
            <span className="when">{shortAgo(note.at, now)}</span>
          </span>
        </span>
      </Link>
    </li>
  );
}
