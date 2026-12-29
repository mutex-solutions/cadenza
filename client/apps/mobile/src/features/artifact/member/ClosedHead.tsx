import { StyleSheet, View } from "react-native";
import { closedWords, type Membership } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { LiveText } from "../../../ui/spoken";
import { Title } from "../../../ui/Title";

/** In place of somebody else's artifact once it doesn't open any more. */
export function ClosedHead({ owner }: { owner: Membership["owner"] }) {
  const { colors } = useTheme();
  const { title, message } = closedWords(owner);
  return (
    <View testID="artifact-closed" style={styles.head}>
      <Title accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
        {title}
      </Title>
      <LiveText style={[styles.message, { color: colors.text2 }]}>{message}</LiveText>
    </View>
  );
}

const styles = StyleSheet.create({
  head: { width: "100%", maxWidth: 560, alignSelf: "center", padding: 16, gap: 12 },
  title: { fontFamily: MONO, fontSize: 24, lineHeight: 30, letterSpacing: -0.5, fontWeight: "700" },
  message: { fontFamily: MONO, fontSize: 14, lineHeight: 22 },
});
