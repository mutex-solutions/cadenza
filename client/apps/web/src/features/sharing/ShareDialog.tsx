/**
 * Share: where should the link live? One card per place, each named with its address: the private link on this
 * source, a public link on each connected source (the link itself once it exists), and the sources you could
 * connect. It starts on the place used last on this browser. Then Send to a person.
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { shareRows, type ShareRow, type ShareSource } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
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
  const { client, source, sources, sync } = useServices();
  const [data, setData] = useState<Loaded | null>(null);
  const [error, setError] = useState<unknown>(null);
  const pending = useRef<symbol | undefined>(undefined);
  const load = useCallback(() => {
    const mine = Symbol();
    pending.current = mine;
    Promise.all([
      client.call("share-hosts"),
      client.call("artifact-copies", { params: { id } }),
      // Whether this source is Public, and whether Cadenza Hosted is switched off; unknown hides neither.
      client.call("version").catch(() => undefined),
    ]).then(
      ([h, c, v]) => {
        if (mine !== pending.current) return;
        setData({ hosts: h.hosts, copies: c.copies, mode: v?.mode, hostedOff: v?.hosted_off });
        setError(null);
      },
      (error: unknown) => {
        if (mine === pending.current) setError(error);
      },
    );
  }, [client, id]);
  useEffect(() => {
    load();
    const stop = sync.onChange((e) => {
      if (!e || (e.kind === "copy.changed" && e.thread === id)) load();
    });
    return () => {
      stop();
      pending.current = undefined;
    };
  }, [id, load, sync]);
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
