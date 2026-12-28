import { useEffect, useState } from "react";
import { AppState, Pressable, StyleSheet } from "react-native";
import { watchUsage, type UsageView } from "@cadenza/app-state";
import type { Client, SyncEngine } from "@cadenza/app-transport";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

/** Under the library: that one source nears its limits, and the way to what it stores. source: its name, when several are connected. */
export function UsageReminder(props: {
  connection: { client: Client; sync: SyncEngine };
  source?: string;
  onSettings: () => void;
  refresh: number;
}) {
  const { client, sync } = props.connection;
  const { colors } = useTheme();
  const [usage, set] = useState<UsageView | null>();
  useEffect(() => {
    const watch = watchUsage(client, sync?.onChange, set);
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") watch.load();
    });
    return () => {
      sub?.remove();
      watch.stop();
    };
  }, [client, sync, props.refresh]);
  if (!usage?.reminder) return null;
  return (
    <Pressable accessibilityRole="link" onPress={props.onSettings} style={styles.reminder}>
      <Text style={[styles.small, { color: colors.muted }]}>
        {props.source ? `${props.source} · ` : ""}
        {usage.reminder}
      </Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 20, flexShrink: 1 },
  reminder: { minHeight: 44, paddingHorizontal: 16, paddingVertical: 12, justifyContent: "center" },
});
