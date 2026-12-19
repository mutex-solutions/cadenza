import { Linking, StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";

/** Open sign-up with terms: "By continuing you accept the Terms", the Terms opening in the browser. */
export function TermsLine(props: { url: string }) {
  const { colors } = useTheme();
  return (
    <Text testID="terms-line" style={[styles.line, { color: colors.muted }]}>
      By continuing you accept the{" "}
      {props.url ? (
        <Text
          accessibilityRole="link"
          style={{ color: colors.accentInk, textDecorationLine: "underline" }}
          onPress={() => void Linking.openURL(props.url)}
        >
          Terms
        </Text>
      ) : (
        "Terms"
      )}
      .
    </Text>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
