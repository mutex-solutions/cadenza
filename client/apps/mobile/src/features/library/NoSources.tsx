import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";

/** The library with no source yet (after Do it later): what's missing, and one way to add it. */
export function NoSources() {
  const { colors } = useTheme();
  const { nav } = useShell();
  return (
    <View style={styles.wrap}>
      <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
        {S.onboarding.emptyTitle}
      </Text>
      <Text style={[styles.p, { color: colors.text2 }]}>{S.onboarding.emptyBody}</Text>
      <Button
        testID="connect-server"
        title={S.onboarding.connectServer}
        kind="primary"
        onPress={() => nav({ type: "push", screen: { name: "add-source" } })}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { padding: 16, paddingTop: 32, gap: 12 },
  h: { fontFamily: MONO, fontSize: 16, fontWeight: "700" },
  p: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
