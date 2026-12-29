/**
 * Share: one card per place a page can live, each named with its address: the private link on this
 * source, the public page on each connected source (its link once it exists), and the sources you could
 * connect. It starts on the place used last on this phone. Then Send a copy. A source that keeps several public
 * pages has the new sheet instead (GiveSheet).
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { StyleSheet } from "react-native";
import {
  shareRows,
  watchShareCopies,
  webUrl,
  type ShareCopies,
  type ShareCopiesWatch,
  type ShareRow,
  type ShareSource,
} from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { useShareDest } from "../../native/shareDest";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { Text } from "../../ui/Text";
import { ConnectDest } from "../sharing/ConnectDest";
import { CopyActions } from "../sharing/CopyActions";
import { CreateLink } from "../sharing/CreateLink";
import { GiveSheet } from "../sharing/GiveSheet";
import { OwnLink } from "../sharing/OwnLink";
import { SaidContext, useSaid } from "../sharing/said";
import { SaidLine } from "../sharing/SaidLine";
import { SendToPerson } from "../sharing/SendToPerson";
import { ShareDest } from "../sharing/ShareDest";
import { ShareLink } from "../sharing/ShareLink";
import { useSteadyBody } from "../sharing/useSteadyBody";

export function ShareSheet(props: {
  id: string | null;
  startAtPeople?: boolean;
  title: string;
  /** What kind of artifact it is; unknown from some places. */
  kind?: string;
  /** A line about what a link shares, e.g. that it shares every page. */
  note?: string;
  /** The version to share; omitted shares the latest. */
  version?: number;
  /** The latest version there is to share: only that one is kept up to date with new versions. */
  latest?: number;
  /** What the page on screen adds to the private link, e.g. "?post=p_1&page=plan". */
  linkQuery?: string;
  /** Closes Share and shows which agents can read it. */
  onAgents?: () => void;
  onClose: () => void;
  pollMs?: number;
}) {
  const { colors } = useTheme();
  const { client, serverUrl, sourceId, sync } = useApp();
  const { sources, toast } = useShell();
  const [data, setData] = useState<ShareCopies>();
  const [error, setError] = useState("");
  const minBody = useSteadyBody();
  const [said, actions] = useSaid(sourceId, props.id);
  const { say } = actions;
  const [lastUsed, remember] = useShareDest(sourceId);
  const id = props.id;
  const watch = useRef<ShareCopiesWatch>(undefined);
  const load = useCallback(() => void watch.current?.reload(), []);
  useEffect(() => {
    setData(undefined);
    setError("");
    if (!id) return;
    const current = watchShareCopies(
      { client, id, onChange: sync.onChange },
      {
        loaded: (data) => {
          setData(data);
          setError("");
        },
        failed: (error) => setError(errorText(error)),
      },
    );
    watch.current = current;
    return current.stop;
  }, [client, id, sync]);
  const onConnected = useCallback(() => {
    toast("Connected");
    say("Connected");
    load();
  }, [toast, say, load]);

  if (!id) return null;
  const here: ShareSource = {
    name: sources.list?.find((s) => s.id === sourceId)?.name ?? "this source",
    url: serverUrl,
    mode: data?.mode,
    hostedOff: data?.hostedOff,
  };
  // On iOS a sheet that leaves React's tree while it still slides up stays over the app, empty: the one that waits for the
  // server is closed instead, and Share comes when it has gone.
  if (!data || data.pages) {
    return (
      <SaidContext.Provider value={actions}>
        <Sheet
          visible={!data}
          title={props.title}
          minBody={minBody}
          onClose={props.onClose}
          footer={<SaidLine said={said} />}
          testID="share-sheet"
        >
          {error ? (
            <>
              <Note tone="error" testID="share-load-error">
                {error}
              </Note>
              <LinkButton inset label="Try again" onPress={load} />
            </>
          ) : (
            <Note>Loading…</Note>
          )}
          {/* It needs none of the answers. */}
          <OwnLink id={id} here={here} query={props.linkQuery} />
        </Sheet>
        {data ? (
          <GiveSheet
            key={id}
            id={id}
            startAtPeople={props.startAtPeople}
            clearSaid={() => say("")}
            title={props.title}
            note={props.note}
            linkQuery={props.linkQuery}
            version={props.version}
            latest={props.latest}
            here={here}
            data={data}
            error={error}
            said={said}
            onPut={(copy) => watch.current?.put(copy)}
            onChanged={load}
            onConnected={onConnected}
            onAgents={props.onAgents}
            onClose={props.onClose}
            pollMs={props.pollMs ?? 2000}
          />
        ) : null}
      </SaidContext.Provider>
    );
  }
  const rows = shareRows(here, data.hosts, data.copies, lastUsed);
  const card = (r: ShareRow) => {
    switch (r.kind) {
      case "private":
        return (
          <ShareDest key="private" icon="lock" title={r.title} address={r.address} line={r.line} last={r.last}>
            <ShareLink
              link={webUrl({ kind: "artifact", origin: new URL(serverUrl).origin, id }) + (props.linkQuery ?? "")}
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
            version={props.version}
            latest={props.latest}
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
    <SaidContext.Provider value={actions}>
      <Sheet visible title={`Share “${props.title}”`} onClose={props.onClose} footer={<SaidLine said={said} />} testID="share-sheet">
        {props.version !== undefined && props.latest !== undefined && props.latest > 1 ? (
          <Text testID="share-version" style={[styles.line, styles.note, { color: colors.text2 }]}>
            Version {props.version} of {props.latest}
          </Text>
        ) : null}
        {props.note ? (
          <Text testID="share-note" style={[styles.line, styles.note, { color: colors.text2 }]}>
            {props.note}
          </Text>
        ) : null}
        <SectionLabel inSheet>Links</SectionLabel>
        {rows.map(card)}
        {error ? (
          <>
            <Note tone="error" testID="share-load-error">
              {error}
            </Note>
            <LinkButton inset label="Try again" onPress={load} />
          </>
        ) : null}
        <SendToPerson id={id} version={props.version} here={here} data={data} onDone={load} />
      </Sheet>
    </SaidContext.Provider>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  note: { paddingHorizontal: 16, paddingBottom: 8 },
});
