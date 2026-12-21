/**
 * Share: where should the link live? One card per place, each named with its address: the private link on this
 * source, a public link on each connected source (the link itself once it exists), and the sources you could
 * connect. Then Send to a person.
 */
import { useCallback, useEffect, useState } from "react";
import { shareRows, type ShareRow, type ShareSource } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { Dialog, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ConnectRow } from "./ConnectRow.tsx";
import { CreateLinkRow } from "./CreateLinkRow.tsx";
import { DestHead } from "./DestHead.tsx";
import { LinkRow } from "./LinkRow.tsx";
import { PublicLinkCard } from "./PublicLinkCard.tsx";
import { SendSection } from "./SendSection.tsx";
import "./sharing.css";

interface Loaded {
  hosts: ShareHost[];
  copies: SentCopy[];
  mode?: string;
  hostedOff?: boolean;
}

export function ShareDialog({
  id,
  title,
  link,
  version,
  latest,
  onClose,
}: {
  id: string;
  title: string;
  link: string;
  /** The version on screen; omitted shares the latest. */
  version?: number;
  /** The latest version there is to share, for saying which one this is. */
  latest?: number;
  onClose: () => void;
}) {
  const { client, source, sources } = useServices();
  const [data, setData] = useState<Loaded | null>(null);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    Promise.all([
      client.call("share-hosts"),
      client.call("artifact-copies", { params: { id } }),
      // Whether this source is Public, and whether Cadenza Hosted is switched off; unknown hides neither.
      client.call("version").catch(() => undefined),
    ]).then(([h, c, v]) => setData({ hosts: h.hosts, copies: c.copies, mode: v?.mode, hostedOff: v?.hosted_off }), setError);
  }, [client, id]);
  useEffect(load, [load]);

  const here: ShareSource = {
    name: source?.name ?? sources.getState().homeName,
    url: source?.url ?? location.origin,
    mode: data?.mode,
    hostedOff: data?.hostedOff,
  };
  // Until the answers arrive only the private link shows: it needs none of them.
  const rows = data ? shareRows(here, data.hosts, data.copies) : shareRows(here, [], []).slice(0, 1);
  const row = (r: ShareRow) => {
    switch (r.kind) {
      case "private":
        return (
          <li key="private" className="cz-dest">
            <DestHead icon="link" title={r.title} address={r.address}>
              {r.line}
            </DestHead>
            <LinkRow link={link} label={r.title} focusFirst />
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
      <section className="share-sec" aria-labelledby="share-where">
        <h3 id="share-where" className="share-lbl">
          Where should the link live?
        </h3>
        <ul className="share-list">{rows.map(row)}</ul>
      </section>
      {data && <SendSection id={id} here={here} hosts={data.hosts} copies={data.copies} version={version} onDone={load} />}
      <ErrorText error={error} />
    </Dialog>
  );
}
