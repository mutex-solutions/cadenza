/** A link on one line with Copy beside it. */
import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";
import { useCopyLink } from "./useCopyLink";

export function ShareLink(props: { link: string; label: string; onCopied?: () => void; testID?: string }) {
  const { colors } = useTheme();
  const copyLink = useCopyLink();
  return (
    <View testID="share-link" style={[styles.link, { backgroundColor: colors.sheet, borderColor: colors.edge }]}>
      <Text numberOfLines={1} ellipsizeMode="middle" style={[styles.mono, { color: colors.text2 }]}>
        {props.link.replace(/^https?:\/\//, "")}
      </Text>
      <LinkButton
        label="Copy"
        accessibilityLabel={`Copy: ${props.label}`}
        testID={props.testID}
        onPress={() => void copyLink(props.link).then(() => props.onCopied?.())}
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
