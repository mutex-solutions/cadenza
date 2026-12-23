/** A draft of a new canvas in Yours ("Draft · not published"): it opens the editor again. */
import type { DraftSummary } from "@cadenza/app-transport/api";
import { shortAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { draftPath, Link } from "../../app/router.tsx";

export function DraftRow({ draft, compact, now }: { draft: DraftSummary; compact: boolean; now: number }) {
  const title = draft.title.trim() || S.library.untitledCanvas;
  return (
    <li className="lrow">
      <Link to={draftPath(draft.id)} className="row" tabIndex={-1} aria-label={`${title}, ${S.library.draftNotPublished}`}>
        <span className="rtx">
          <span className="ttl">{title}</span>
          {!compact && <span className="what">{S.library.draftNotPublished}</span>}
          <span className="meta" aria-hidden="true">
            {compact && <span className="flag">{S.library.draft}</span>}
            <span className="when">{shortAgo(draft.updated_at, now)}</span>
          </span>
        </span>
      </Link>
    </li>
  );
}
