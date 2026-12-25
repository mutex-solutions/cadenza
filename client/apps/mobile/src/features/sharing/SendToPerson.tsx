/** Share → Send to a person: one or several, by @handle or email, then the copies people have. Via shows only with a choice. */
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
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
  copiesSentLine,
  viaChoice,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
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
  const { toast } = useShell();
  const { hosts, copies, left } = props.data;
  const [people] = useState(() => new PeopleList(readRecipient));
  const { busy, typed } = useSyncExternalStore(people.subscribe, people.getState);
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
  async function send() {
    const done = await sendCopies(client, people, { id: props.id, hostId, version: props.version });
    if (!done) return;
    props.onDone();
    setFailed({ line: copiesNotSentLine(done), typed: people.getState().typed });
    if (!done.failed.length) toast(copiesSentLine(done));
    else if (!open.current) toast(copiesNotSentLine(done, true));
  }
  return (
    <>
      <SectionLabel inSheet>Send to a person</SectionLabel>
      <View style={[styles.card, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
        <View style={styles.row}>
          <PeopleField people={people} label="Email or @handle" onSubmit={() => void send()} />
          <Button
            title={sendLabel(people.count())}
            kind="primary"
            size="small"
            busy={busy}
            disabled={!typed && !people.count()}
            onPress={() => void send()}
            testID="share-send"
          />
        </View>
        {limit ? <LiveText style={[styles.small, { color: colors.text }]}>{limit}</LiveText> : null}
        <Text style={[styles.small, { color: colors.muted }]}>They get a read-only copy. Someone new gets a request first.</Text>
        {pick ? <Segmented label="Via" options={via} value={hostId} onChange={setHostId} testID="share-via" /> : null}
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
  row: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", justifyContent: "flex-end", gap: 8 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
