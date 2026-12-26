import { StyleSheet, View } from "react-native";
import { closedWords, type Membership } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { LiveText } from "../../../ui/spoken";
import { Text } from "../../../ui/Text";

/** In place of somebody else's artifact once it doesn't open any more. */
export function ClosedHead({ owner }: { owner: Membership["owner"] }) {
  const { colors } = useTheme();
  const { title, message } = closedWords(owner);
  return (
    <View testID="artifact-closed" style={styles.head}>
      <Text accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
        {title}
      </Text>
      <LiveText style={[styles.message, { color: colors.text2 }]}>{message}</LiveText>
    </View>
  );
}

const styles = StyleSheet.create({
  head: { paddingHorizontal: 16, paddingTop: 14, gap: 8 },
  title: { fontFamily: MONO, fontSize: 18, lineHeight: 26, fontWeight: "700" },
  message: { fontFamily: MONO, fontSize: 14, lineHeight: 21 },
});
