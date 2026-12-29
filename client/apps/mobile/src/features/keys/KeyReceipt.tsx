/** One request after it was answered, or closed without an answer, and Stop. The rules are in @cadenza/app-state/keys/receipt. */
import { useEffect, useMemo, useRef, useSyncExternalStore } from "react";
import { StyleSheet, View } from "react-native";
import { canStop, Receipt, receiptFace, receiptWords } from "@cadenza/app-state/keys/receipt";
import { strongest } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { LinkButton } from "../../ui/LinkButton";
import { Message } from "../../ui/Message";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { useWholeWords } from "../../ui/wholeWords";
import type { RequestSlot } from "./slots";

export function KeyReceipt({ row, reload, onOpenComputer, crypto, pins, store }: RequestSlot) {
  const { client } = useApp();
  const { colors } = useTheme();
  const receipt = useMemo(() => new Receipt({ client, tools: { crypto, pins, store }, strongest }), [client, crypto, pins, store]);
  const { known, busy, error, unchecked } = useSyncExternalStore(receipt.subscribe, receipt.getState);
  const latest = useRef(reload);
  useEffect(() => {
    latest.current = reload;
  });
  useEffect(() => receipt.show(row, () => latest.current()), [receipt, row]);
  const { title, address, lines, warning, next } = receiptFace(row, known, strongest, agentKeys);
  const wrong = error ?? unchecked;
  const whole = useWholeWords(title, styles.title.fontSize);
  return (
    <View testID="key-receipt" style={styles.receipt}>
      <LiveText accessibilityRole="header" {...whole} style={[styles.title, { color: colors.text }, whole.style]}>
        {title}
      </LiveText>
      {address ? (
        <Text style={[styles.address, { color: colors.text, backgroundColor: colors.sheet2, borderColor: colors.line }]}>{address}</Text>
      ) : null}
      {lines.map(({ name, value }) => (
        <View key={name} accessible style={styles.line}>
          <Text style={[styles.text, styles.name, { color: colors.muted }]}>{name}</Text>
          <Text style={[styles.text, styles.value, { color: colors.text }]}>{value}</Text>
        </View>
      ))}
      {warning ? (
        <View accessibilityRole="alert" style={[styles.warning, { borderColor: colors.danger }]}>
          <Text style={[styles.text, { color: colors.text }]}>{warning}</Text>
        </View>
      ) : null}
      {next ? <Text style={[styles.text, { color: colors.text }]}>{next}</Text> : null}
      {wrong ? <Message kind="error">{errorText(wrong)}</Message> : null}
      {canStop(row) ? <Button title={agentKeys.stop} busy={busy} onPress={() => void receipt.stop()} /> : null}
      <LinkButton label={receiptWords.toComputer} onPress={() => onOpenComputer(row.machine)} />
    </View>
  );
}

const styles = StyleSheet.create({
  receipt: { gap: 12, paddingTop: 16 },
  title: { fontFamily: MONO, fontSize: 17, lineHeight: 24, fontWeight: "700" },
  address: { fontFamily: MONO, fontSize: 20, lineHeight: 28, fontWeight: "700", borderWidth: 1, borderRadius: 10, padding: 12 },
  line: { flexDirection: "row", flexWrap: "wrap", columnGap: 12 },
  text: { fontFamily: MONO, fontSize: 14, lineHeight: 21 },
  name: { minWidth: 88 },
  value: { flexShrink: 1 },
  warning: { borderWidth: 1, borderRadius: 10, padding: 12 },
});
