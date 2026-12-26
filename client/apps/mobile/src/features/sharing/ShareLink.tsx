/** A link on one line with Copy beside it; "" while it is read. waits: it is asked for again, so what shows may be the old one. */
import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";
import { useCopyLink } from "./useCopyLink";

export function ShareLink(props: {
  link: string;
  label: string;
  waits?: boolean;
  onCopy?: () => void;
  onCopied?: () => void;
  testID?: string;
}) {
  const { colors } = useTheme();
  const copyLink = useCopyLink();
  const copy = async () => {
    await copyLink(props.link);
    props.onCopied?.();
  };
  return (
    <View testID="share-link" style={[styles.link, { backgroundColor: colors.sheet, borderColor: colors.edge }]}>
      <Text numberOfLines={1} ellipsizeMode="middle" style={[styles.mono, { color: colors.text2 }]}>
        {props.link.replace(/^https?:\/\//, "") || "…"}
      </Text>
      <LinkButton
        label="Copy"
        disabled={!props.link || props.waits}
        accessibilityLabel={`Copy: ${props.label}`}
        testID={props.testID}
        onPress={props.onCopy ?? (() => void copy())}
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
