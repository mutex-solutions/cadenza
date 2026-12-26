import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { olderVersion, putBackWords, putVersionBack, whenServerSays, type OlderVersion } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Text } from "../../ui/Text";

/** Under the version tabs while an earlier version shows: puts it back as a new version, on a server that can. */
export function PutBack(props: {
  view: ThreadView;
  postId?: string;
  /** The new version's post. */
  onDone: (postId: string) => void;
  /** Something may have changed meanwhile. */
  onRefused: () => void;
  /** Somebody else's artifact you can only view: it says that this is an earlier version, and offers nothing. */
  received?: boolean;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [can, setCan] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const older = olderVersion(props.view, props.postId);
  const asks = !!older && !props.received;
  useEffect(() => (asks ? whenServerSays(client, "put-back", setCan) : undefined), [client, asks]);
  useEffect(() => setError(""), [props.postId]);

  async function put(v: OlderVersion) {
    setBusy(true);
    setError("");
    try {
      const out = await putVersionBack(client, v);
      toast(putBackWords.done(v));
      props.onDone(out.post_id);
    } catch (e) {
      setError(errorText(e));
      props.onRefused();
    } finally {
      setBusy(false);
    }
  }

  if (!older) return null;
  return (
    <View testID="older-version" style={styles.box}>
      <Text style={[styles.text, { color: colors.muted }]}>{putBackWords.older}</Text>
      {can && asks ? <LinkButton testID="put-back" label={putBackWords.action} disabled={busy} onPress={() => void put(older)} /> : null}
      {error ? <Note tone="error">{error}</Note> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  box: { marginTop: 12 },
  text: { fontFamily: MONO, fontSize: 13, lineHeight: 20 },
});
