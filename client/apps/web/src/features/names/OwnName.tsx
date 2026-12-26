/** Your @name in Settings → People: the one that is live or kept for you, the ones you had, and changing it. */
import { useState } from "react";
import { dayOf, keptName } from "@cadenza/app-state";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ChangeName } from "./ChangeName.tsx";

export function OwnName({
  people: p,
  server,
  onChanged,
}: {
  people: PeopleSettings;
  server: string;
  onChanged: (p: PeopleSettings) => void;
}) {
  /** What the dialog's field starts with, while it is open. */
  const [start, setStart] = useState<string>();
  const kept = keptName(p);
  // The server refuses a change before that day, so there is nothing to press.
  const later = p.handle ? p.handle_change_at : undefined;
  const old = (p.old_handles ?? []).filter((o) => o.handle !== p.handle);
  return (
    <>
      <li className="set-cell set-request">
        <span className="set-tx">
          {S.names.title}
          {p.handle && <small>{S.names.on(p.handle, server)}</small>}
          {kept && !p.handle_taken && <small>{S.names.kept(kept)}</small>}
          {kept && p.handle_taken && <small>{S.names.taken(p.handle_taken, kept)}</small>}
          {later && <small>{S.names.changeAt(dayOf(later))}</small>}
        </span>
        {!later && (
          <button type="button" className="set-link" aria-label={`${S.names.change} your @name`} onClick={() => setStart(p.handle || kept)}>
            {S.names.change}
          </button>
        )}
      </li>
      {old.map((o) => (
        <li key={o.handle} className="set-cell set-request">
          <span className="set-tx">
            @{o.handle}
            <small>{S.names.keptUntil(dayOf(o.until))}</small>
          </span>
          {!later && (
            <button type="button" className="set-link" aria-label={`${S.names.takeBack}: @${o.handle}`} onClick={() => setStart(o.handle)}>
              {S.names.takeBack}
            </button>
          )}
        </li>
      ))}
      {start !== undefined && <ChangeName people={p} start={start} onClose={() => setStart(undefined)} onChanged={onChanged} />}
    </>
  );
}
