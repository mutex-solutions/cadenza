import { StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { Text } from "../../ui/Text";

/** The heading above the files others want to share with you. */
export function ShareRequestsHead() {
  const { colors } = useTheme();
  return (
    <View style={styles.shareHead} accessible accessibilityRole="header" accessibilityLabel={S.sharing.requests}>
      <Icon name="users" size={16} color={colors.accent} />
      <Text style={[styles.shareTitle, { color: colors.text }]}>{S.sharing.requests}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  shareHead: { flexDirection: "row", alignItems: "center", gap: 8, paddingTop: 22, paddingBottom: 10, paddingHorizontal: 16 },
  shareTitle: { fontFamily: MONO, fontSize: 16, lineHeight: 22, fontWeight: "500" },
});
