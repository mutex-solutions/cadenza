/** The library's one card about notifications on this phone: turn them on, or the way to the phone's settings. */
import { useEffect } from "react";
import { StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { PHONE_SYSTEM } from "../../native/phoneSystem";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { FaultRow } from "../../ui/FaultRow";
import { Note } from "../../ui/Note";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { TROUBLE } from "../settings/notifications/trouble";

const words = S.notifications;

export function NotifyCard() {
  const { colors } = useTheme();
  const notify = useShell().notify;
  const look = notify?.look;
  // Settings may have changed it meanwhile.
  useEffect(() => look?.(), [look]);
  if (!notify?.card) return null;
  const { problem, busy } = notify;
  const { card } = notify;
  if (card.kind !== "ask") {
    const [said, fix, onFix] =
      card.kind === "blocked"
        ? [words.blocked(PHONE_SYSTEM), words.openSettings, notify.openSettings]
        : card.kind === "mended"
          ? [words.reconnected]
          : [TROUBLE[card.fault].words, TROUBLE[card.fault].fix, notify.turnOn];
    return (
      <View testID="notify-card" style={styles.fault}>
        <CellGroup>
          <FaultRow
            head={words.title}
            words={notify.name ? `${notify.name} · ${said}` : said}
            fix={fix && onFix ? { label: fix, disabled: busy, onPress: onFix } : undefined}
            done={card.kind === "mended"}
          />
        </CellGroup>
      </View>
    );
  }
  const sub = notify.name ? words.askFrom(notify.name) : "";
  return (
    <View testID="notify-card" style={[styles.box, { backgroundColor: colors.sheet, borderColor: colors.line }]}>
      <Title accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
        {words.ask}
      </Title>
      {sub ? <Text style={[styles.sub, { color: colors.muted }]}>{sub}</Text> : null}
      {problem ? <Note tone="error">{problem.text}</Note> : null}
      <View style={styles.actions}>
        {problem?.refused ? (
          <Button size="small" kind="primary" title={words.openSettings} onPress={notify.openSettings} testID="notify-settings" />
        ) : (
          <Button size="small" kind="primary" title={words.turnOn} busy={busy} onPress={notify.turnOn} testID="notify-on" />
        )}
        <Button size="small" title={words.notNow} disabled={busy} onPress={notify.notNow} testID="notify-later" />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  box: { marginHorizontal: 16, marginTop: 12, padding: 14, borderWidth: StyleSheet.hairlineWidth, borderRadius: 16 },
  fault: { marginHorizontal: 16, marginTop: 12 },
  title: { fontFamily: MONO, fontSize: 15, lineHeight: 22, fontWeight: "600" },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 19, marginTop: 2 },
  actions: { flexDirection: "row", flexWrap: "wrap", gap: 10, marginTop: 12 },
});
