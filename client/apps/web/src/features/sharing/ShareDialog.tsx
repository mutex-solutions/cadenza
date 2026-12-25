/**
 * Share: where should the link live? One card per place, each named with its address: the private link on this
 * source, a public link on each connected source (the link itself once it exists), and the sources you could
 * connect. It starts on the place used last on this browser. Then Send to a person.
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { shareRows, watchShareCopies, type ShareCopies, type ShareCopiesWatch, type ShareRow, type ShareSource } from "@cadenza/app-state";
import { Dialog, ErrorText } from "@cadenza/ui-web";
import { shareDestPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { ConnectRow } from "./ConnectRow.tsx";
import { CreateLinkRow } from "./CreateLinkRow.tsx";
import { DestHead } from "./DestHead.tsx";
import { LinkRow } from "./LinkRow.tsx";
import { PublicLinkCard } from "./PublicLinkCard.tsx";
import { SendSection } from "./SendSection.tsx";
import "./sharing.css";

export function ShareDialog({
  id,
  title,
  link,
  version: onScreen,
  latest,
  note: aboutPages,
  onClose,
}: {
  id: string;
  title: string;
  link: string;
  /** The version on screen; omitted shares the latest. */
  version?: number;
  /** The latest version there is to share, for saying which one this is. */
  latest?: number;
  /** A line about what a link shares, e.g. that it shares every page. */
  note?: string;
  onClose: () => void;
}) {
  // Read once: a version that arrives while the dialog is open changes neither what is shared nor what it says about it.
  const [{ version, note }] = useState({ version: onScreen, note: aboutPages });
  const { client, source, sources, sync } = useServices();
  const [data, setData] = useState<ShareCopies | null>(null);
  const [error, setError] = useState<unknown>(null);
  const watch = useRef<ShareCopiesWatch>(undefined);
  const load = useCallback(() => void watch.current?.reload(), []);
  useEffect(() => {
    const current = watchShareCopies(
      { client, id, onChange: sync.onChange },
      {
        loaded: (data) => {
          setData(data);
          setError(null);
        },
        failed: setError,
      },
    );
    watch.current = current;
    return current.stop;
  }, [client, id, sync]);
  // Read once: the card Share starts on stays put while the dialog is open.
  const [lastUsed] = useState(() => shareDestPref.get());
  const list = useRef<HTMLUListElement>(null);
  const loaded = data !== null;
  useEffect(() => {
    if (loaded) list.current?.querySelector<HTMLElement>("[data-share-start]")?.focus();
  }, [loaded]);

  const here: ShareSource = {
    name: source?.name ?? sources.getState().homeName,
    url: source?.url ?? location.origin,
    mode: data?.mode,
    hostedOff: data?.hostedOff,
  };
  // Until the answers arrive only the private link shows: it needs none of them.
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
        return <CreateLinkRow key={`create ${r.hostId}`} id={id} row={r} version={version} latest={latest} onDone={load} />;
      case "link":
        return <PublicLinkCard key={r.copy.id} row={r} onChanged={load} />;
      case "connect":
        return <ConnectRow key={r.hosted ? "hosted" : "another"} row={r} onConnected={load} />;
    }
  };
  return (
    <Dialog title={`Share “${title}”`} onClose={onClose}>
      {version !== undefined && latest !== undefined && latest > 1 ? (
        <p className="cz-hint">
          Sharing version {version} of {latest}
        </p>
      ) : null}
      {note ? <p className="cz-hint">{note}</p> : null}
      <section className="share-sec" aria-labelledby="share-where">
        <h3 id="share-where" className="share-lbl">
          Where should the link live?
        </h3>
        <ul ref={list} className="share-list">
          {rows.map(row)}
        </ul>
      </section>
      {data && <SendSection id={id} here={here} hosts={data.hosts} copies={data.copies} version={version} onDone={load} />}
      <ErrorText error={error} />
    </Dialog>
  );
}
