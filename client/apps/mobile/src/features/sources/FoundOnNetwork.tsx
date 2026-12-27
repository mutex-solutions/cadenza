import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { S } from "@cadenza/strings";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { MONO, useTheme } from "../../theme";
import { OptionCard } from "../../ui/OptionCard";
import { LiveText } from "../../ui/spoken";

/**
 * Stop promising a scan when no native error arrives (e.g. iOS without multicast entitlement). The hint shows from the
 * start: a person should not wait this long to learn where the address is.
 */
const SCANNING_NOTICE_MS = 25_000;

function modeLabel(mode: DiscoveredServer["mode"]): string {
  return mode === "local" ? "Local" : "Public";
}

/** "Found on this network": Cadenza servers heard over UDP multicast; tapping one connects to it. */
export function FoundOnNetwork(props: {
  servers: DiscoveredServer[];
  scanning: boolean;
  busyUrl?: string;
  onChoose: (server: DiscoveredServer) => void;
  /** Discovery couldn't start (no Wi-Fi, no permission). */
  failed?: boolean;
  /** Look again; its button is there while nothing is found, and can be pressed once this search is over. */
  onRetry?: () => void;
}) {
  const { colors } = useTheme();
  const [noticeExpired, setNoticeExpired] = useState(false);
  /** Which search this is: each one gets its whole time. */
  const [search, setSearch] = useState(0);

  useEffect(() => {
    if (!props.scanning || props.servers.length > 0) {
      setNoticeExpired(false);
      return;
    }
    const timer = setTimeout(() => setNoticeExpired(true), SCANNING_NOTICE_MS);
    return () => clearTimeout(timer);
  }, [props.scanning, props.servers.length, search]);

  if (props.servers.length === 0) {
    const looking = props.scanning && !noticeExpired;
    const { onRetry } = props;
    if (!looking && !onRetry) return null;
    const again = () => {
      setNoticeExpired(false);
      setSearch((n) => n + 1);
      onRetry?.();
    };
    return (
      <View style={styles.wrap}>
        <LiveText style={[styles.label, { color: colors.muted }]}>
          {looking ? S.onboarding.looking : props.failed ? S.onboarding.discoveryOff : S.onboarding.noneFound}
        </LiveText>
        <Text style={[styles.hint, { color: colors.muted }]}>{S.onboarding.whereAddress}</Text>
        {onRetry ? (
          <OptionCard
            testID="discovery-retry"
            title={looking ? S.onboarding.searching : S.onboarding.retry}
            icon="search"
            busy={looking}
            onPress={again}
          />
        ) : null}
      </View>
    );
  }
  return (
    <View style={styles.wrap}>
      <LiveText accessibilityRole="header" style={[styles.label, { color: colors.muted }]}>
        {S.onboarding.found}
      </LiveText>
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
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
