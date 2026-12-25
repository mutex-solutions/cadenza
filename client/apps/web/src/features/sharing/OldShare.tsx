/**
 * Share on a server from before public pages had a name, an end and a switch: one card per place a page can live, each
 * named with its address: the private link on this source, the public page on each connected source, and the sources
 * you could connect. It starts on the place used last on this browser. Then Send a copy.
 */
import { useEffect, useRef, useState } from "react";
import { shareRows, type ShareCopies, type ShareRow, type ShareSource } from "@cadenza/app-state";
import { shareDestPref } from "../../app/prefs.ts";
import { ConnectRow } from "./ConnectRow.tsx";
import { CreateLinkRow } from "./CreateLinkRow.tsx";
import { DestHead } from "./DestHead.tsx";
import { LinkRow } from "./LinkRow.tsx";
import { PublicLinkCard } from "./PublicLinkCard.tsx";
import { SendSection } from "./SendSection.tsx";
import type { Shared } from "./shared.ts";

export function OldShare({ what, here, data }: { what: Shared; here: ShareSource; data: ShareCopies | null }) {
  const { id, link, version, latest, note, reload } = what;
  // Read once: the card Share starts on stays put while the dialog is open.
  const [lastUsed] = useState(() => shareDestPref.get());
  const list = useRef<HTMLUListElement>(null);
  const loaded = data !== null;
  useEffect(() => {
    if (loaded) list.current?.querySelector<HTMLElement>("[data-share-start]")?.focus();
  }, [loaded]);
  // Without the answers only the private link shows: it needs none of them.
  const rows = data ? shareRows(here, data.hosts, data.copies, lastUsed) : shareRows(here, [], []).slice(0, 1);
  const row = (r: ShareRow) => {
    switch (r.kind) {
      case "private":
        return (
          <li key="private" className="cz-dest" data-last={r.last || undefined}>
            <DestHead icon="link" title={r.title} address={r.address} last={r.last}>
              {r.line}
            </DestHead>
            <LinkRow link={link} label={r.title} start={r.start} onCopied={() => shareDestPref.set(r.dest)} />
          </li>
        );
      case "create":
        return <CreateLinkRow key={`create ${r.hostId}`} id={id} row={r} version={version} latest={latest} onDone={reload} />;
      case "link":
        return <PublicLinkCard key={r.copy.id} row={r} onChanged={reload} />;
      case "connect":
        return <ConnectRow key={r.hosted ? "hosted" : "another"} row={r} onConnected={reload} />;
    }
  };
  return (
    <>
      {version !== undefined && latest !== undefined && latest > 1 ? (
        <p className="cz-hint">
          Version {version} of {latest}
        </p>
      ) : null}
      {note ? <p className="cz-hint">{note}</p> : null}
      <section className="share-sec" aria-labelledby="share-where">
        <h3 id="share-where" className="share-lbl">
          Publish
        </h3>
        <ul ref={list} className="share-list">
          {rows.map(row)}
        </ul>
      </section>
      {data && <SendSection id={id} here={here} data={data} version={version} onDone={reload} />}
    </>
  );
}
