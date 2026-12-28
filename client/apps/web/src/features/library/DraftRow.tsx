/** A canvas that has no version yet, in Yours: only you have it ("Only you"), and its row opens it to write on. */
import type { DraftSummary } from "@cadenza/app-transport/api";
import { shortAgo, type RowFacts } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { draftPath, Link } from "../../app/router.tsx";
import { DraftMenu } from "./DraftMenu.tsx";
import { openRowMenu } from "./rowEl.ts";
import { FactLines, TitleLine } from "./RowText.tsx";

export function DraftRow({ draft, compact, now }: { draft: DraftSummary; compact: boolean; now: number }) {
  const title = draft.title.trim() || draft.first_line || S.libraryLater.untitledCanvas;
  const facts: RowFacts = {
    from: { name: "You", mark: "you", tip: ["From you", draft.client_name].filter(Boolean).join(" · ") },
    type: S.libraryLater.note,
    details: draft.client_name ? [draft.client_name] : [],
    see: { icon: "me", words: [], tip: S.libraryLater.onlyYouSee },
    wait: { tone: "quiet", icon: "pen", text: S.libraryLater.draftRow, short: S.libraryLater.draft },
    starred: false,
    also: "",
    when: shortAgo(draft.updated_at, now),
    label: `${title}, ${S.libraryLater.onlyYou}`,
  };
  return (
    <li className="lrow" onContextMenu={openRowMenu}>
      <Link to={draftPath(draft.id)} className="row" tabIndex={-1} aria-label={facts.label}>
        <span className="rtx">
          <TitleLine when={facts.when}>{title}</TitleLine>
          <FactLines facts={facts} compact={compact} />
        </span>
      </Link>
      <DraftMenu draft={draft} title={title} />
    </li>
  );
}
