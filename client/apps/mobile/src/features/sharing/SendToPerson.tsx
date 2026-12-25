/** Share → Send to a person: by @handle or email, then the copies people have. Via shows only with a choice. */
import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { personCopies, personCopy, recipientError, sendVia, viaChoice, type ShareSource } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { Text, TextInput } from "../../ui/Text";
import { CopyActions } from "./CopyActions";
import { ShareDest } from "./ShareDest";
import { useAct } from "./useAct";

export function SendToPerson(props: {
  id: string;
  /** The version to send; omitted means the latest. */
  version?: number;
  here: ShareSource;
  hosts: ShareHost[];
  copies: SentCopy[];
  onDone: () => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [issue, setIssue] = useState("");
  const [to, setTo] = useState("");
  const [chosen, setHostId] = useState("");
  const act = useAct(props.onDone);
  const via = sendVia(props.here, props.hosts);
  const { hostId, pick } = viaChoice(via, chosen);
  const who = to.trim();
  async function send() {
    const problem = recipientError(who);
    setIssue(problem);
    if (problem) return;
    const body = { to: who, host_id: hostId || undefined, version: props.version };
    const ok = await act.run(() => client.call("copy-send", { params: { id: props.id }, body }));
    if (!ok) return;
    toast(`Sent to ${who}`);
    setTo("");
  }
  return (
    <>
      <SectionLabel inSheet>Send to a person</SectionLabel>
      <View style={[styles.card, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
        <View style={styles.row}>
          <TextInput
            accessibilityLabel="Email or @handle"
            value={to}
            onChangeText={(text) => {
              setIssue("");
              act.forget();
              setTo(text);
            }}
            autoCapitalize="none"
            autoCorrect={false}
            keyboardType="email-address"
            placeholder="@handle or email"
            placeholderTextColor={colors.mutedOnFill}
            style={[styles.to, { color: colors.text, backgroundColor: colors.surface, borderColor: colors.line }]}
            testID="share-to"
          />
          <Button
            title="Send"
            kind="primary"
            size="small"
            busy={act.busy}
            disabled={!who}
            onPress={() => void send()}
            testID="share-send"
          />
        </View>
        <Text style={[styles.small, { color: colors.muted }]}>They get a read-only copy. Someone new gets a request first.</Text>
        {pick ? <Segmented label="Via" options={via} value={hostId} onChange={setHostId} testID="share-via" /> : null}
        {issue || act.error ? (
          <Note tone="error" testID="share-error">
            {issue || act.error}
          </Note>
        ) : null}
      </View>
      {personCopies(props.copies).map((c) => {
        const words = personCopy(c, props.here, props.hosts);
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
  row: { flexDirection: "row", alignItems: "center", gap: 8 },
  to: { flex: 1, minWidth: 0, minHeight: 44, borderWidth: 1, borderRadius: 12, paddingHorizontal: 12, fontFamily: MONO, fontSize: 15 },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
