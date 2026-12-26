import { S } from "@cadenza/strings";
import { useClosedNotes } from "../../../app/keptNotes.ts";
import { Link } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { editPath } from "../paths.ts";
import "../member/memberLine.css";

/** On the page of somebody else's note: words you wrote there are only in this browser, and the way to them. */
export function ClosedNoteLine({ id }: { id: string }) {
  const { source } = useServices();
  if (!useClosedNotes(source?.id ?? "home").some((n) => n.artifactId === id)) return null;
  return (
    <p className="cz-hint cz-not-saved" role="status">
      {S.member.notSaved} ·{" "}
      <Link to={editPath(id)} className="cz-link">
        {S.member.showWords}
      </Link>
    </p>
  );
}
