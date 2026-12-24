/**
 * Share: where should the link live? One card per place, each named with its address: the private link on this
 * source, a public link on each connected source (the link itself once it exists), and the sources you could
 * connect. It starts on the place used last on this phone. Then Send to a person.
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { StyleSheet } from "react-native";
import { shareRows, webUrl, type ShareRow, type ShareSource } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { useShareDest } from "../../native/shareDest";
import { MONO, useTheme } from "../../theme";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { Text } from "../../ui/Text";
import { ConnectDest } from "../sharing/ConnectDest";
import { CopyActions } from "../sharing/CopyActions";
import { CreateLink } from "../sharing/CreateLink";
import { SendToPerson } from "../sharing/SendToPerson";
import { ShareDest } from "../sharing/ShareDest";
import { ShareLink } from "../sharing/ShareLink";

interface Loaded {
  hosts: ShareHost[];
  copies: SentCopy[];
  mode?: string;
  hostedOff?: boolean;
}

export function ShareSheet(props: { id: string | null; title: string; onClose: () => void; pollMs?: number }) {
  const { colors } = useTheme();
  const { client, serverUrl, sourceId, sync } = useApp();
  const { sources, toast } = useShell();
  const [data, setData] = useState<Loaded>();
  const [error, setError] = useState("");
  const [lastUsed, remember] = useShareDest(sourceId);
  const id = props.id;
  const pending = useRef<symbol | undefined>(undefined);

  const load = useCallback(() => {
    if (!id) return;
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
        setError("");
      },
      (e: unknown) => {
        if (mine === pending.current) setError(errorText(e));
      },
    );
  }, [client, id]);
  useEffect(() => {
    setData(undefined);
    setError("");
    if (!id) return;
    load();
    const stop = sync.onChange((e) => {
      if (!e || (e.kind === "copy.changed" && e.thread === id)) load();
    });
    return () => {
      stop();
      pending.current = undefined;
    };
  }, [id, load, sync]);
  const onConnected = useCallback(() => {
    toast("Connected. Public links can live there now");
    load();
  }, [toast, load]);

  if (!id) return null;
  const here: ShareSource = {
    name: sources.list?.find((s) => s.id === sourceId)?.name ?? "this source",
    url: serverUrl,
    mode: data?.mode,
    hostedOff: data?.hostedOff,
  };
  // Until the answers arrive only the private link shows: it needs none of them.
  const rows = data ? shareRows(here, data.hosts, data.copies, lastUsed) : shareRows(here, [], []).slice(0, 1);
  const card = (r: ShareRow) => {
    switch (r.kind) {
      case "private":
        return (
          <ShareDest key="private" icon="lock" title={r.title} address={r.address} line={r.line} last={r.last}>
            <ShareLink
              link={webUrl({ kind: "artifact", origin: new URL(serverUrl).origin, id })}
              label={r.title}
              onCopied={() => remember(r.dest)}
              testID="share-copy-private"
            />
          </ShareDest>
        );
      case "create":
        return (
          <CreateLink
            key={`create ${r.hostId}`}
            id={id}
            row={r}
            onDone={() => {
              remember(r.dest);
              load();
            }}
          />
        );
      case "link":
        return (
          <ShareDest key={r.copy.id} icon="globe" title={r.title} address={r.address} last={r.last} testID={`share-link-${r.copy.id}`}>
            {r.copy.link ? <ShareLink link={r.copy.link} label={r.title} onCopied={() => remember(r.dest)} /> : null}
            <Text style={[styles.line, { color: colors.text2 }]}>{r.line}</Text>
            <Text style={[styles.line, { color: colors.muted }]}>{r.status}</Text>
            <CopyActions copy={r.copy} words={r} onChanged={load} />
          </ShareDest>
        );
      case "connect":
        return <ConnectDest key={r.hosted ? "hosted" : "another"} row={r} onConnected={onConnected} pollMs={props.pollMs ?? 2000} />;
    }
  };
  return (
    <Sheet visible title={`Share “${props.title}”`} onClose={props.onClose} testID="share-sheet">
      <SectionLabel inSheet>Where should the link live?</SectionLabel>
      {rows.map(card)}
      {error ? (
        <Note tone="error" testID="share-load-error">
          {error}
        </Note>
      ) : null}
      {data ? <SendToPerson id={id} here={here} hosts={data.hosts} copies={data.copies} onDone={load} /> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
