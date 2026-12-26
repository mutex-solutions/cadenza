/** Share → Send a copy: one or several, by @name or email, then the copies people have. Via shows only with a choice. */
import { useEffect, useRef, useState, useSyncExternalStore, type ComponentRef } from "react";
import { StyleSheet, View } from "react-native";
import {
  limitLine,
  copiesNotSentLine,
  PeopleList,
  personCopies,
  personCopy,
  readRecipient,
  sendCopies,
  sendLabel,
  sendVia,
  sourceId,
  copiesSentLine,
  viaChoice,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { useSheetScroll } from "../../ui/sheetScroll";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { OfferedPeople } from "../names/OfferedPeople";
import { SeenAs } from "../names/SeenAs";
import { useNameLine, useNameLineState } from "../names/useNameLine";
import { CopyActions } from "./CopyActions";
import { PeopleField } from "./PeopleField";
import { ShareDest } from "./ShareDest";

export function SendToPerson(props: {
  id: string;
  /** The version to send; omitted means the latest. */
  version?: number;
  here: ShareSource;
  data: ShareCopies;
  onDone: () => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { sources, toast } = useShell();
  const { hosts, copies, left } = props.data;
  const [people] = useState(() => new PeopleList(readRecipient));
  const { boxes, busy, typed } = useSyncExternalStore(people.subscribe, people.getState);
  const [failed, setFailed] = useState({ line: "", typed: "" });
  const [chosen, setHostId] = useState("");
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => void (open.current = false);
  }, []);
  const via = sendVia(props.here, hosts);
  const { hostId, pick } = viaChoice(via, chosen);
  const limit = limitLine(people, hostId, left);
  const [typing, setTyping] = useState(false);
  const who = useRef<ComponentRef<typeof View>>(null);
  const show = useSheetScroll();
  const line = useNameLine(client, hostId);
  const name = useNameLineState(line);
  // A server with @names, or one this goes through that keeps one for you: the others say handle, as they always did.
  const names = !!(name?.field || name?.name);
  // People belong to the server the copy goes through: only a source you are signed in to here can say who they are.
  const host = hosts.find((h) => h.id === hostId);
  const conn = host ? sources.conns[sourceId(host.url)] : undefined;
  const asks = host ? (conn?.signedIn ? conn.client : undefined) : client;
  async function send() {
    if (!line) return;
    const done = await sendCopies(client, people, { id: props.id, hostId, chosen, version: props.version, line });
    if (!done) return;
    props.onDone();
    setFailed({ line: copiesNotSentLine(done), typed: people.getState().typed });
    if (done.failed.length && !open.current) toast(copiesNotSentLine(done, true));
    else if (done.sent.length) toast(copiesSentLine(done));
  }
  return (
    <>
      <SectionLabel inSheet>Send a copy</SectionLabel>
      <View style={[styles.card, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
        <View ref={who} testID="share-who" collapsable={false} style={styles.who} onLayout={() => typing && show(who.current)}>
          <PeopleField
            people={people}
            label={names ? S.names.recipient : "Email or @handle"}
            empty={names ? undefined : "Add @handles or emails"}
            onSubmit={() => void send()}
            onFocus={() => {
              setTyping(true);
              show(who.current);
            }}
          />
          {asks ? (
            <OfferedPeople
              client={asks}
              typed={typing ? typed : undefined}
              chosen={boxes.map((b) => b.name)}
              server={pick ? via.find((v) => v.value === hostId)?.label : undefined}
              known={name?.field === "known"}
              onPick={(who) => people.choose(who)}
            />
          ) : null}
        </View>
        <SeenAs line={line} where="send" busy={busy} />
        <Button
          title={sendLabel(people.count())}
          kind="primary"
          size="small"
          busy={busy}
          disabled={!typed && !people.count()}
          onPress={() => void send()}
          testID="share-send"
        />
        {limit ? <LiveText style={[styles.small, { color: colors.text }]}>{limit}</LiveText> : null}
        <Text style={[styles.small, { color: colors.muted }]}>They get a read-only copy. Someone new gets a request first.</Text>
        {pick ? <Segmented label="Via" options={via} value={hostId} onChange={setHostId} disabled={busy} testID="share-via" /> : null}
        {failed.line && !busy && (!typed || typed === failed.typed) ? (
          <Note tone="error" testID="share-error">
            {failed.line}
          </Note>
        ) : null}
      </View>
      {personCopies(copies).map((c) => {
        const words = personCopy(c, props.here, hosts);
        return (
          <ShareDest key={c.id} icon="users" title={words.title} line={words.status} testID={`share-person-${c.id}`}>
            <CopyActions copy={c} words={words} onChanged={props.onDone} />
          </ShareDest>
        );
      })}
    </>
  );
}

const styles = StyleSheet.create({
  card: { borderWidth: 1, borderRadius: 14, padding: 12, gap: 10 },
  who: { gap: 10 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
