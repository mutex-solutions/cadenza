import { useRef, useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { invitationWords, looksLikeWarning, personLabel, sharedLine, timeAgo, usedBeforeLine, wasLine } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { SeenAs } from "../names/SeenAs";
import { sendAs, useNameLine } from "../names/useNameLine";
import type { ShareActions } from "./useShareRequests";
import { LiveText } from "../../ui/spoken";

/**
 * A share request in a sheet: who sent what kind of thing; the title only after Show title, never the content. An artifact itself has no
 * title to show: the server tells it once you are in.
 */
export function ShareRequestCard(props: { item: SharedItem; sourceName?: string; actions: ShareActions; onDone?: () => void }) {
  const { colors } = useTheme();
  const { item, actions } = props;
  const [title, setTitle] = useState<string>();
  const [busy, setBusy] = useState(false);
  const running = useRef(false);
  const [error, setError] = useState("");
  const [blocking, setBlocking] = useState(false);
  const invited = item.what === "original" ? invitationWords(item) : undefined;
  const { from } = item;
  const warnings = [looksLikeWarning(from), usedBeforeLine(from)].filter(Boolean);
  const line = useNameLine(actions.client);

  /** f says whether it is done; the card stays when not. */
  async function run(f: () => Promise<boolean>) {
    // A second tap can come before the buttons are off.
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setError("");
    try {
      if (await f()) props.onDone?.();
    } catch (err) {
      setError(errorText(err));
    } finally {
      running.current = false;
      setBusy(false);
    }
  }
  const refuse = (decision: string) =>
    void run(async () => {
      await actions.decide(item, decision, title);
      return true;
    });
  const accept = (decision: string) =>
    void run(() => sendAs(line, ({ as }) => (as ? actions.decide(item, decision, title, as) : actions.decide(item, decision, title))));
  const showTitle = () =>
    void run(async () => {
      setTitle(await actions.title(item.id));
      return false;
    });

  return (
    <View testID={`share-request-${item.id}`} style={[styles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <Text style={[styles.q, { color: colors.text }]}>{invited?.title ?? sharedLine(item, title)}</Text>
      {from.handle ? null : <Text style={[styles.small, { color: colors.text2 }]}>{S.names.noName}</Text>}
      <Text style={[styles.small, { color: colors.text2 }]}>
        {[from.handle && `@${from.handle} on ${from.server}`, from.handle && wasLine(from), props.sourceName, timeAgo(item.created_at)]
          .filter(Boolean)
          .join(" · ")}
      </Text>
      {warnings.map((w) => (
        <Text key={w} style={[styles.small, { color: colors.danger }]}>
          {w}
        </Text>
      ))}
      <Text style={[styles.small, { color: colors.mutedOnFill }]}>{invited?.may ?? S.sharing.requestsHint}</Text>
      {title === undefined && !invited ? (
        <Pressable accessibilityRole="button" onPress={showTitle} disabled={busy} style={styles.link}>
          <Text style={[styles.linkText, { color: colors.accentInk }]}>{S.sharing.showTitle}</Text>
        </Pressable>
      ) : null}
      <SeenAs line={line} where="accept" busy={busy} />
      {error && !blocking ? <LiveText style={[styles.small, { color: colors.danger }]}>{error}</LiveText> : null}
      {invited ? (
        <>
          <Button title={S.door.accept} kind="primary" size="small" disabled={busy} onPress={() => accept("once")} />
          <Button title={S.door.decline} size="small" disabled={busy} onPress={() => refuse("decline")} />
        </>
      ) : (
        <>
          <View style={styles.row}>
            <Button title={S.sharing.decline} size="small" grow disabled={busy} onPress={() => refuse("decline")} />
            <Button title={S.sharing.acceptOnce} kind="primary" size="small" grow disabled={busy} onPress={() => accept("once")} />
          </View>
          <Button title={S.sharing.acceptAlways} size="small" disabled={busy} onPress={() => accept("always")} />
        </>
      )}
      <Pressable
        accessibilityRole="button"
        // A block of a copy's sender has an Undo; this one closes what they opened to you, so it is said first.
        onPress={() => (invited ? setBlocking(true) : refuse("block"))}
        disabled={busy}
        style={styles.link}
      >
        <Text style={[styles.linkText, { color: colors.danger }]}>{S.sharing.block}</Text>
      </Pressable>
      {invited ? (
        <ConfirmSheet
          visible={blocking}
          title={`${S.sharing.block}?`}
          message={`${personLabel(from)}${from.name && from.handle ? ` (@${from.handle})` : ""}\n\n${S.member.blocking}`}
          confirmLabel={S.sharing.block}
          cancelLabel="Cancel"
          danger
          busy={busy}
          error={error}
          onConfirm={() => refuse("block")}
          onCancel={() => setBlocking(false)}
        />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    borderLeftWidth: 2.5,
    borderTopRightRadius: 14,
    borderBottomRightRadius: 14,
    paddingTop: 14,
    paddingHorizontal: 16,
    paddingBottom: 8,
    gap: 10,
  },
  q: { fontFamily: MONO, fontSize: 19, lineHeight: 27, fontWeight: "500" },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  row: { flexDirection: "row", flexWrap: "wrap", gap: 10 },
  link: { minHeight: 44, justifyContent: "center", alignSelf: "flex-start" },
  linkText: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
});
