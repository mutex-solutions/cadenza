import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../theme";
import { Button } from "../ui/Button";
import { Text } from "../ui/Text";
import { Title } from "../ui/Title";

/** What the app shows when a screen failed to draw: what happened and a way back. */
export function ScreenProblem(props: { onRetry: () => void; trying?: boolean; onBack?: () => void }) {
  const { colors } = useTheme();
  return (
    <View style={styles.box} accessibilityRole="alert">
      <Title accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
        Something went wrong
      </Title>
      <Text style={[styles.body, { color: colors.muted }]}>Cadenza couldn't show this screen.</Text>
      <Button title="Try again" kind="primary" busy={props.trying} onPress={props.onRetry} />
      {props.onBack ? <Button title="Back" onPress={props.onBack} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  box: { flex: 1, justifyContent: "center", paddingHorizontal: 28, gap: 12 },
  title: { fontFamily: MONO, fontSize: 20, lineHeight: 26, fontWeight: "700" },
  body: { fontFamily: MONO, fontSize: 14.5, lineHeight: 21, marginBottom: 8 },
});
