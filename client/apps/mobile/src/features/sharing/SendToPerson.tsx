/** Share → Send a copy, on an older server: one or several, by @name or email, then the copies people have. Via shows only with a choice. */
import { useState } from "react";
import { StyleSheet, View } from "react-native";
import {
  HOST_GONE,
  PeopleList,
  personCopies,
  personCopy,
  readRecipient,
  sendCopies,
  sendLabel,
  accountFirstLine,
  limitLine,
  nobodyToSend,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { SeenAs } from "../names/SeenAs";
import { useNameLine, useNameLineState } from "../names/useNameLine";
import { CopyActions } from "./CopyActions";
import { PeopleToReach } from "./PeopleToReach";
import { ShareDest } from "./ShareDest";
import { useDoubtHandles } from "./useDoubtHandles";
import { usePeopleSend } from "./usePeopleSend";
import { useVia } from "./useVia";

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
  const { hosts, copies } = props.data;
  const [people] = useState(() => new PeopleList(readRecipient));
  const { options, hostId, chosen, name: server, pick, gone, current, setHostId } = useVia(props.here, hosts);
  useDoubtHandles(people, gone ? undefined : { at: hostId, name: server }, chosen);
  const limit = limitLine(people, hostId, props.data.left);
  const hint = accountFirstLine(people, hostId, props.data);
  const line = useNameLine(client, hostId, gone);
  const me = useNameLineState(line);
  // A server with @names, or one this goes through that keeps one for you: the others say handle, as they always did.
  const names = !!(me?.field || me?.name);
  const { busy, empty, failed, send } = usePeopleSend(
    people,
    async () =>
      gone ? undefined : line && sendCopies(client, people, { id: props.id, hostId, chosen, current, version: props.version, line }),
    props.onDone,
  );
  return (
    <>
      <SectionLabel inSheet>Send a copy</SectionLabel>
      {nobodyToSend(props.here, hosts) && !(gone && chosen) ? (
        <Note testID="share-alone">{S.shareOriginal.alone(props.here.name, S.shareOriginal.inWebApp)}</Note>
      ) : (
        <View style={[styles.card, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
          <PeopleToReach
            people={people}
            label={names ? S.names.recipient : "Email or @name"}
            empty={names ? undefined : "@name or email"}
            hosts={hosts}
            hostId={hostId}
            on={hostId ? server : undefined}
            server={pick ? server : undefined}
            line={line}
            onSubmit={() => void send()}
          />
          <SeenAs line={line} where="send" busy={busy} />
          <Button
            title={sendLabel(people.count())}
            kind="primary"
            size="small"
            busy={busy}
            disabled={empty || gone}
            onPress={() => void send()}
            testID="share-send"
          />
          {limit ? <LiveText style={[styles.small, { color: colors.text }]}>{limit}</LiveText> : null}
          {hint ? <LiveText style={[styles.small, { color: colors.muted }]}>{hint}</LiveText> : null}
          <Text style={[styles.small, { color: colors.muted }]}>They get a read-only copy. Someone new gets a request first.</Text>
          {pick ? (
            <Segmented
              label="Via"
              options={options}
              value={gone ? "gone" : hostId}
              onChange={setHostId}
              disabled={busy}
              testID="share-via"
            />
          ) : null}
          {gone ? <Note tone="error">{HOST_GONE}</Note> : null}
          {failed ? (
            <Note tone="error" testID="share-error">
              {failed}
            </Note>
          ) : null}
        </View>
      )}
      {personCopies(copies).map((c) => {
        const words = personCopy(c, props.here, hosts);
        return (
          <ShareDest
            key={c.id}
            icon={c.audience === "link" ? "link" : "users"}
            title={words.title}
            line={words.status}
            testID={`share-person-${c.id}`}
          >
            <CopyActions copy={c} words={words} onChanged={props.onDone} />
          </ShareDest>
        );
      })}
    </>
  );
}

const styles = StyleSheet.create({
  card: { borderWidth: 1, borderRadius: 14, padding: 12, gap: 10 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
