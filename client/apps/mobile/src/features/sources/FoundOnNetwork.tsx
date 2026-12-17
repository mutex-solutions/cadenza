import { useEffect, useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { MONO, useTheme } from "../../theme";

const FOUND_TITLE = "Found on this network";
const SCANNING = "Looking for servers on your network…";
/** Stop promising a scan when no native error arrives (e.g. iOS without multicast entitlement). */
const SCANNING_NOTICE_MS = 25_000;

function modeLabel(mode: DiscoveredServer["mode"]): string {
  return mode === "local" ? "Local" : "Public";
}

/**
 * "Found on this network" on the Add a source screen: Cadenza servers heard
 * over UDP multicast, above the manual server address field. Tapping one only
 * fills the address; the person still presses Continue to sign in.
 */
export function FoundOnNetwork(props: { servers: DiscoveredServer[]; scanning: boolean; onChoose: (server: DiscoveredServer) => void }) {
  const { colors } = useTheme();
  const [noticeExpired, setNoticeExpired] = useState(false);

  useEffect(() => {
    if (!props.scanning || props.servers.length > 0) {
      setNoticeExpired(false);
      return;
    }
    const timer = setTimeout(() => setNoticeExpired(true), SCANNING_NOTICE_MS);
    return () => clearTimeout(timer);
  }, [props.scanning, props.servers.length]);

  if (props.servers.length === 0) {
    return props.scanning && !noticeExpired ? (
      <Text accessibilityLiveRegion="polite" style={[styles.scanning, { color: colors.muted }]}>
        {SCANNING}
      </Text>
    ) : null;
  }
  return (
    <View style={styles.wrap}>
      <Text accessibilityRole="header" style={[styles.title, { color: colors.muted }]}>
        {FOUND_TITLE}
      </Text>
      {props.servers.map((server) => {
        const badge = modeLabel(server.mode);
        return (
          <Pressable
            key={server.serverId}
            testID={`discovered-${server.serverId}`}
            accessibilityRole="button"
            accessibilityLabel={`${server.name}, ${badge}, ${server.url}`}
            onPress={() => props.onChoose(server)}
            style={({ pressed }) => [styles.item, { borderColor: colors.line, backgroundColor: pressed ? colors.surface : colors.sheet }]}
          >
            <View style={styles.top}>
              <Text style={[styles.name, { color: colors.text }]}>{server.name}</Text>
              <Text style={[styles.badge, { color: colors.muted, borderColor: colors.line }]}>{badge}</Text>
            </View>
            <Text style={[styles.url, { color: colors.muted }]}>{server.url}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 6 },
  title: { fontFamily: MONO, fontSize: 12 },
  item: { borderWidth: 1, borderRadius: 8, paddingHorizontal: 12, paddingVertical: 10, gap: 2 },
  top: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: 8 },
  name: { fontFamily: MONO, fontSize: 14, fontWeight: "700", flexShrink: 1 },
  badge: { fontFamily: MONO, fontSize: 11, borderWidth: 1, borderRadius: 4, paddingHorizontal: 6, paddingVertical: 1 },
  url: { fontFamily: MONO, fontSize: 12 },
  scanning: { fontFamily: MONO, fontSize: 12 },
});
