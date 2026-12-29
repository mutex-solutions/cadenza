import { useCallback, useEffect, useRef, useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import * as WebBrowser from "expo-web-browser";
import { systemScreen } from "../../native/systemScreen";
import { doorUrl, letYourselfIn, newestOnly } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { LinkButton } from "../../ui/LinkButton";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { useTitleFocus } from "../../ui/useTitleFocus";
import { SeenAs } from "../names/SeenAs";
import { sendAs, useNameLine } from "../names/useNameLine";
import { ScreenBar } from "../settings/ScreenBar";
import { doorClosed, doorWords, haveWords } from "./doorWords";

/**
 * What a link to somebody's artifact opens: who shares what kind of thing, and Accept. Looking changes nothing and tells
 * nobody. For who is in already it goes on to the artifact at once,
 * or says first that the link changes nothing for them.
 */
export function DoorScreen(props: { origin: string; token: string; onBack: () => void }) {
  const { colors } = useTheme();
  const { client, sourceId } = useApp();
  const { nav, sources } = useShell();
  const { token, onBack } = props;
  const [item, setItem] = useState<SharedItem>();
  const [failure, setFailure] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const ask = useRef(newestOnly()).current;
  const line = useNameLine(client);

  const open = useCallback((id: string) => nav({ type: "open", source: sourceId, id }), [nav, sourceId]);
  // A link that gives more than you have doesn't raise you: that is said before the artifact opens.
  const enter = useCallback((it: SharedItem) => (it.link_role ? setItem(it) : open(it.id)), [open]);
  const look = useCallback(() => {
    const newest = ask();
    setFailure(undefined);
    client.call("share-link-look", { body: { token } }).then(
      (it) => {
        if (!newest()) return;
        if (it.state === "accepted") enter(it);
        else setItem(it);
      },
      (e: unknown) => newest() && setFailure(e),
    );
  }, [client, token, ask, enter]);
  useEffect(() => {
    look();
    return () => void ask();
  }, [look, ask]);

  async function accept() {
    const newest = ask();
    setBusy(true);
    setFailure(undefined);
    try {
      await sendAs(line, async (as) => {
        const it = await client.call("share-link-accept", { body: { token, ...as } });
        letYourselfIn(client, it);
        sources.library.returned(sourceId, it.id);
        if (newest()) enter(it);
      });
    } catch (e) {
      if (newest()) setFailure(e);
    } finally {
      setBusy(false);
    }
  }

  const closed = doorClosed(failure);
  const have = item?.link_role ? item : undefined;
  const words = item && !have && !closed ? doorWords(item) : undefined;
  const says = closed ?? (have && haveWords(have));
  const title = says?.title ?? words?.title ?? (failure ? S.door.unreached : "");
  const heading = useTitleFocus(title);
  const text = [styles.text, { color: colors.text2 }];
  return (
    <View style={[styles.fill, { backgroundColor: colors.bg }]}>
      <ScreenBar title="" onBack={onBack} />
      <ScrollView testID="share-door" contentContainerStyle={styles.content}>
        {title ? (
          <Title ref={heading} accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
            {title}
          </Title>
        ) : null}
        {says ? <LiveText style={text}>{says.how}</LiveText> : null}
        {words ? (
          <>
            <Text style={[styles.from, { color: colors.muted }]}>{words.from}</Text>
            <Text style={text}>{words.may}</Text>
            <SeenAs line={line} where="accept" busy={busy} />
          </>
        ) : null}
        {failure && !closed ? (
          <LiveText style={[styles.text, { color: words ? colors.danger : colors.text2 }]}>{errorText(failure)}</LiveText>
        ) : null}
        {words ? (
          <View style={styles.buttons}>
            <Button title={S.door.accept} kind="primary" busy={busy} onPress={() => void accept()} testID="door-accept" />
            <Button title={S.door.decline} disabled={busy} onPress={onBack} testID="door-decline" />
            <LinkButton
              label={S.door.report}
              disabled={busy}
              onPress={() => void systemScreen(() => WebBrowser.openBrowserAsync(doorUrl({ origin: props.origin, token })))}
              testID="door-report"
            />
          </View>
        ) : closed ? null : have ? (
          <Button title={S.door.open} kind="primary" onPress={() => open(have.id)} testID="door-open" />
        ) : failure ? (
          <Button title="Try again" onPress={look} />
        ) : (
          <LiveText style={[styles.text, { color: colors.muted }]}>Loading…</LiveText>
        )}
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  content: { padding: 16, paddingBottom: 40, gap: 12, width: "100%", maxWidth: 560, alignSelf: "center" },
  title: { fontFamily: MONO, fontSize: 24, lineHeight: 30, fontWeight: "700", letterSpacing: -0.5 },
  from: { fontFamily: MONO, fontSize: 13, lineHeight: 20 },
  text: { fontFamily: MONO, fontSize: 14, lineHeight: 22 },
  buttons: { gap: 10, marginTop: 8 },
});
