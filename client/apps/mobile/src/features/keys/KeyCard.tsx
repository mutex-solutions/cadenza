/** One request that waits: what it is for, the field, Send and Refuse. The rules are in @cadenza/app-state/keys/card. */
import { useEffect, useRef, useState } from "react";
import { AppState, StyleSheet, View } from "react-native";
import { cardWords, firstCardView, RequestCard, stopLine, usableKey, type CardFace } from "@cadenza/app-state/keys/card";
import { strongest } from "@cadenza/key-card";
import { S } from "@cadenza/strings";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { LinkButton } from "../../ui/LinkButton";
import { Message } from "../../ui/Message";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import type { RequestSlot } from "./slots";

/** Whether the app left the front. A phone that can't say yet is starting the app, in front. */
const isAway = () => AppState.currentState === "background" || AppState.currentState === "inactive";

export function KeyCard({ row, reload, show, onOpenComputer, crypto, pins, store, phone }: RequestSlot) {
  const { client } = useApp();
  const { colors } = useTheme();
  const [view, setView] = useState(firstCardView);
  const [front, setFront] = useState(() => !isAway());
  const card = useRef<RequestCard<typeof store>>(undefined);
  const latest = useRef({ row, reload, show });
  useEffect(() => {
    latest.current = { row, reload, show };
  });
  // One card for one request: another id, or another source, starts with an empty field.
  useEffect(() => {
    const mine = new RequestCard({
      client,
      row: latest.current.row,
      tools: { crypto, pins, store },
      strongest,
      phone,
      reload: () => latest.current.reload(),
      show: (now) => latest.current.show(now),
      tell: setView,
    });
    card.current = mine;
    const sub = AppState.addEventListener("change", (state) => {
      setFront(state === "active");
      if (state === "active") mine.back();
      else mine.leave();
    });
    // The app may have come to the front since this was drawn, before anybody listened.
    setFront(!isAway());
    // Opened behind another app, as from a notification: it covers itself, and asks for the unlock once it is in front.
    if (isAway()) mine.leave();
    void mine.open();
    return () => {
      sub.remove();
      mine.close();
    };
  }, [client, row.id, crypto, pins, store, phone]);

  // What the phone keeps as a picture of the app, for its list of open ones, has nothing of the card.
  if (!front) return <View testID="key-cover" style={styles.cover} />;
  const { step, face, typed, stop, error } = view;
  const sending = step === "sending";
  const again = stop === "failed" || stop === "still-locked" || stop === "unsure";
  return (
    <View testID="key-card" style={styles.card}>
      {face && <Asked face={face} />}
      {step === "open" && face && (
        <Field
          label={face.label || agentKeys.key}
          value={typed}
          onChangeText={(text) => card.current?.type(text)}
          error={typed && !usableKey(typed) ? cardWords.badKey : undefined}
          secureTextEntry
          autoComplete="off"
          textContentType="none"
          importantForAutofill="no"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
        />
      )}
      {stop && stop !== "failed" && <Message>{stopLine(stop, view.name)}</Message>}
      {error ? <Message kind="error">{errorText(error)}</Message> : null}
      <View style={styles.buttons}>
        {stop !== "over" && stop !== "unsure" && stop !== "late" && (
          <Button title={agentKeys.refuse} onPress={() => void card.current?.refuse()} disabled={sending} />
        )}
        {again && <Button title={stop === "unsure" ? cardWords.check : S.names.again} onPress={() => void card.current?.open()} grow />}
        {(step === "open" || sending) && face && (
          <Button
            kind="primary"
            title={agentKeys.send}
            onPress={() => void card.current?.send()}
            busy={sending}
            disabled={!sending && !usableKey(typed)}
            grow
          />
        )}
      </View>
      {face && face.says.length > 0 && (
        <View style={[styles.says, { borderColor: colors.lineStrong }]}>
          <Text style={[styles.small, { color: colors.muted }]}>{agentKeys.agentSays}</Text>
          {face.says.map((words, i) => (
            <Text key={i} numberOfLines={2} style={[styles.text, { color: colors.text2 }]}>
              {`“${words}”`}
            </Text>
          ))}
        </View>
      )}
      <LinkButton label={cardWords.toComputer} onPress={() => onOpenComputer(row.machine)} />
    </View>
  );
}

/** Which computer asks, for which address, and what that means. */
function Asked({ face }: { face: CardFace }) {
  const { colors } = useTheme();
  const warning = face.warn === "no" ? undefined : agentKeys[face.warn === "yes" ? "admin" : "unknown"];
  return (
    <>
      <Title accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
        {cardWords.asks(face.name)}
      </Title>
      <Text style={[styles.address, { color: colors.text, backgroundColor: colors.sheet2, borderColor: colors.line }]}>{face.address}</Text>
      <Text style={[styles.text, { color: colors.text }]}>{agentKeys.use(face.name, face.address, face.until)}</Text>
      {warning && (
        <View accessibilityRole="alert" style={[styles.warning, { borderColor: colors.danger }]}>
          <Text style={[styles.text, styles.strong, { color: colors.text }]}>{warning.title(face.name)}</Text>
          <Text style={[styles.text, { color: colors.text }]}>{warning.text}</Text>
        </View>
      )}
    </>
  );
}

const styles = StyleSheet.create({
  cover: { minHeight: 480 },
  card: { gap: 14, paddingTop: 16 },
  title: { fontFamily: MONO, fontSize: 17, lineHeight: 24, fontWeight: "700" },
  address: { fontFamily: MONO, fontSize: 20, lineHeight: 28, fontWeight: "700", borderWidth: 1, borderRadius: 10, padding: 12 },
  text: { fontFamily: MONO, fontSize: 14, lineHeight: 21 },
  strong: { fontWeight: "700" },
  small: { fontFamily: MONO, fontSize: 12, lineHeight: 18 },
  warning: { borderWidth: 1, borderRadius: 10, padding: 12, gap: 4 },
  buttons: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  says: { borderLeftWidth: 2, paddingLeft: 12, gap: 4 },
});
