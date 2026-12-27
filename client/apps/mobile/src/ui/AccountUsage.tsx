// Usage belongs to one signed-in source. The library names it when several are connected.
import { useEffect, useState } from "react";
import { AppState, Pressable, StyleSheet, View } from "react-native";
import { pendingUsage, watchUsage, type UsageView } from "@cadenza/app-state";
import type { Client, SyncEngine } from "@cadenza/app-transport";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import { CellGroup } from "./CellGroup";
import { Note } from "./Note";
import { SectionLabel } from "./SectionLabel";
import { Text } from "./Text";

interface Props {
  connection: { client: Client; sync: SyncEngine };
  title?: string;
  source?: string;
  onSettings?: () => void;
  refresh?: number;
  publicMode?: boolean;
  admin?: boolean;
}

export function AccountUsage({ connection, title = "Usage", source, onSettings, refresh, publicMode, admin }: Props) {
  const { client, sync } = connection;
  const { colors } = useTheme();
  const [usage, set] = useState<UsageView | null>();
  const [expanded, toggle] = useState(false);
  useEffect(() => {
    const watch = watchUsage(client, sync?.onChange, set);
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") watch.load();
    });
    return () => {
      sub?.remove();
      watch.stop();
    };
  }, [client, sync, refresh]);
  const notice = usage?.notice;
  if (onSettings) {
    return usage?.reminder ? (
      <Pressable accessibilityRole="link" onPress={onSettings} style={styles.reminder}>
        <Text style={[styles.small, { color: colors.muted }]}>
          {source ? `${source} · ` : ""}
          {usage.reminder}
        </Text>
      </Pressable>
    ) : null;
  }
  const other = usage?.other(publicMode, admin) ?? [];
  return (
    <>
      <SectionLabel>{title}</SectionLabel>
      <CellGroup>
        {(usage?.rows ?? pendingUsage).map(({ label, value, percent }) => (
          <View key={label} style={styles.row} accessible accessibilityLabel={`${label}: ${value}`}>
            <View style={styles.line}>
              <Text style={[styles.label, { color: colors.text }]}>{label}</Text>
              <Text style={[styles.value, { color: colors.muted }]}>{value}</Text>
            </View>
            {percent !== null && (
              <View style={{ backgroundColor: colors.line, borderRadius: 4 }}>
                <View style={{ height: 4, width: `${percent}%`, backgroundColor: colors.accent, opacity: 0.88, borderRadius: 4 }} />
              </View>
            )}
          </View>
        ))}
      </CellGroup>
      {notice ? <Note tone="strong">{notice}</Note> : null}
      {usage === null ? <Note>Usage unavailable</Note> : null}
      {usage ? <Note>{usage.hint}</Note> : null}
      {other.length > 0 ? (
        <Pressable accessibilityRole="button" accessibilityState={{ expanded }} onPress={() => toggle(!expanded)} style={styles.disclosure}>
          <Icon name={expanded ? "down" : "chev"} size={16} color={colors.muted} />
          <Text style={[styles.small, { color: colors.muted }]}>Other limits</Text>
        </Pressable>
      ) : null}
      {expanded && other.map((t) => <Note key={t}>{t}</Note>)}
    </>
  );
}
const styles = StyleSheet.create({
  row: { paddingHorizontal: 16, paddingVertical: 12, gap: 8 },
  line: { flexDirection: "row", flexWrap: "wrap", alignItems: "baseline", justifyContent: "space-between", gap: 6 },
  label: { fontFamily: MONO, fontSize: 16, lineHeight: 24, flexShrink: 1 },
  value: { fontFamily: MONO, fontSize: 14, lineHeight: 20, flexShrink: 1 },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 20, flexShrink: 1 },
  reminder: { minHeight: 44, paddingHorizontal: 16, paddingVertical: 12, justifyContent: "center" },
  disclosure: { flexDirection: "row", alignItems: "center", gap: 6, paddingHorizontal: 4, minHeight: 44, marginTop: 8 },
});
