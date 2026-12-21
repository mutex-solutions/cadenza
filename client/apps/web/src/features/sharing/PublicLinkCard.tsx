/** A public link that exists: the link with Copy, one sentence saying where the copy lives, then its controls. */
import type { ShareRow } from "@cadenza/app-state";
import { shareDestPref } from "../../app/prefs.ts";
import { CopyControls } from "./CopyControls.tsx";
import { DestHead } from "./DestHead.tsx";
import { LinkRow } from "./LinkRow.tsx";

export function PublicLinkCard({ row, onChanged }: { row: Extract<ShareRow, { kind: "link" }>; onChanged: () => void }) {
  return (
    <li className="cz-dest" data-last={row.last || undefined}>
      <DestHead icon="globe" title={row.title} address={row.address} last={row.last} />
      {row.copy.link ? (
        <LinkRow link={row.copy.link} label={row.title} start={row.start} onCopied={() => shareDestPref.set(row.dest)} />
      ) : null}
      <p className="share-line">
        {row.line}
        <small>{row.status}</small>
      </p>
      <CopyControls copy={row.copy} words={row} onChanged={onChanged} />
    </li>
  );
}
