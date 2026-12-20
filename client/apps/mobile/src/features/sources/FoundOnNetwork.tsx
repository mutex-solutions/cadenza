import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { S } from "@cadenza/strings";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { MONO, useTheme } from "../../theme";
import { OptionCard } from "../../ui/OptionCard";

/** Stop promising a scan when no native error arrives (e.g. iOS without multicast entitlement). */
const SCANNING_NOTICE_MS = 25_000;

function modeLabel(mode: DiscoveredServer["mode"]): string {
  return mode === "local" ? "Local" : "Public";
}

/**
 * "Found on this network" on Connect your server: Cadenza servers heard over
 * UDP multicast, one card each with its name, Local or Public, and address.
 * Tapping one connects to it.
 */
export function FoundOnNetwork(props: {
  servers: DiscoveredServer[];
  scanning: boolean;
  busyUrl?: string;
  onChoose: (server: DiscoveredServer) => void;
  /** Discovery couldn't start (no Wi-Fi, no permission). */
  failed?: boolean;
  /** Look again; shown once a scan finds nothing. */
  onRetry?: () => void;
}) {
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
    if (props.scanning && !noticeExpired) {
      return (
        <Text accessibilityLiveRegion="polite" style={[styles.label, { color: colors.muted }]}>
          {S.onboarding.looking}
        </Text>
      );
    }
    if (!props.onRetry) return null;
    // Nothing found: say why it happens and where the address is, and offer to look again (round 1 #20).
    return (
      <View style={styles.wrap}>
        <Text accessibilityLiveRegion="polite" style={[styles.label, { color: colors.muted }]}>
          {props.failed ? S.onboarding.discoveryOff : S.onboarding.noneFound}
        </Text>
        <Text style={[styles.hint, { color: colors.muted }]}>{S.onboarding.whereAddress}</Text>
        <OptionCard
          testID="discovery-retry"
          title={S.onboarding.retry}
          hint={S.onboarding.retryHint}
          icon="search"
          onPress={props.onRetry}
        />
      </View>
    );
  }
  return (
    <View style={styles.wrap}>
      <Text accessibilityRole="header" style={[styles.label, { color: colors.muted }]}>
        {S.onboarding.found}
      </Text>
      {props.servers.map((server) => (
        <OptionCard
          key={server.serverId}
          testID={`discovered-${server.serverId}`}
          title={server.name}
          badge={modeLabel(server.mode)}
          hint={server.url}
          busy={props.busyUrl === server.url}
          disabled={!!props.busyUrl && props.busyUrl !== server.url}
          onPress={() => props.onChoose(server)}
        />
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 8 },
  label: { fontFamily: MONO, fontSize: 13 },
  hint: { fontSize: 14, lineHeight: 20 },
});
