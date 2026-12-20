import { ScrollView, StyleSheet, View } from "react-native";
import { SourceScope, useShell } from "../../app/shell";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { ScreenBar } from "./ScreenBar";
import { SourceSettings } from "./SourceSettings";

/**
 * One source's own settings (round 1: the phone holds several sources, so
 * each gets its page): what has access to it, sharing, agents' access,
 * notifications and the server, with nothing from other sources mixed in.
 */
export function SourceSettingsScreen({ sourceId }: { sourceId: string }) {
  const { colors } = useTheme();
  const { sources, nav } = useShell();
  const conn = sources.conns[sourceId];
  const name = conn?.source.name ?? sourceId;
  return (
    <View style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScreenBar title="" backLabel="Settings" onBack={() => nav({ type: "pop" })} />
      <ScrollView testID="source-settings" contentContainerStyle={styles.wrap} keyboardShouldPersistTaps="handled">
        <Text accessibilityRole="header" style={[styles.h1, { color: colors.text }]}>
          {name}
        </Text>
        {conn ? <Text style={[styles.sub, { color: colors.muted }]}>{new URL(conn.source.url).host}</Text> : null}
        {conn?.signedIn ? (
          <SourceScope sourceId={sourceId}>
            <SourceSettings name={name} many={false} hasClient={!!conn.client} />
          </SourceScope>
        ) : (
          <Text style={[styles.sub, { color: colors.muted }]}>Sign in to this source to see its settings.</Text>
        )}
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { paddingHorizontal: 16, paddingBottom: 48, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  h1: { fontFamily: MONO, fontSize: 30, lineHeight: 36, fontWeight: "700", letterSpacing: -0.6, marginTop: 4 },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginBottom: 8 },
});
