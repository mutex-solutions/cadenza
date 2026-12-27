/** A canvas that has no version yet, in Yours: only you have it ("Only you"), and its row opens it to write on. */
import type { DraftSummary } from "@cadenza/app-transport/api";
import { shortAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { draftPath, Link } from "../../app/router.tsx";
import { DraftMenu } from "./lazy.tsx";
import { openRowMenu } from "./rowEl.ts";

export function DraftRow({ draft, compact, now }: { draft: DraftSummary; compact: boolean; now: number }) {
  const title = draft.title.trim() || draft.first_line || S.library.untitledCanvas;
  const mine = (
    <>
      <Icon name="me" size={14} />
      <span>{S.library.onlyYou}</span>
    </>
  );
  return (
    <li className="lrow" onContextMenu={openRowMenu}>
      <Link to={draftPath(draft.id)} className="row" tabIndex={-1} aria-label={`${title}, ${S.library.onlyYou}`}>
        <span className="rtx">
          <span className="ttl">{title}</span>
          {!compact && <span className="what acc">{mine}</span>}
          <span className="meta" aria-hidden="true">
            {compact && <span className="flag">{mine}</span>}
            <span className="when">{shortAgo(draft.updated_at, now)}</span>
          </span>
        </span>
      </Link>
      <DraftMenu draft={draft} title={title} />
    </li>
  );
}
