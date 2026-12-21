/** A link on one line with Copy beside it. */
import * as Clipboard from "expo-clipboard";
import { StyleSheet, View } from "react-native";
import { useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";

export function ShareLink(props: { link: string; label: string; onCopied?: () => void; testID?: string }) {
  const { colors } = useTheme();
  const { toast } = useShell();
  return (
    <View style={[styles.link, { backgroundColor: colors.surface, borderColor: colors.line }]}>
      <Text numberOfLines={1} ellipsizeMode="middle" style={[styles.mono, { color: colors.text2 }]}>
        {props.link.replace(/^https?:\/\//, "")}
      </Text>
      <LinkButton
        label="Copy"
        accessibilityLabel={`Copy: ${props.label}`}
        testID={props.testID}
        onPress={() =>
          void Clipboard.setStringAsync(props.link).then(() => {
            toast("Link copied");
            props.onCopied?.();
          })
        }
      />
    </View>
  );
}

const styles = StyleSheet.create({
  link: {
    flexDirection: "row",
    alignItems: "center",
    gap: 8,
    borderWidth: 1,
    borderRadius: 10,
    paddingLeft: 12,
    paddingRight: 10,
    minHeight: 44,
  },
  mono: { fontFamily: MONO, fontSize: 13, flex: 1 },
});
