// One hit target on an answer card or beside the files in a writing sheet.
import { Pressable, StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../../theme";
import { Icon } from "../../../ui/Icon";
import { Text } from "../../../ui/Text";

export function AttachButton(props: {
  icon: "clip" | "image" | "canvas";
  label: string;
  off?: boolean;
  count?: number;
  testID?: string;
  onPress: () => void;
}) {
  const { colors, scheme } = useTheme();
  const clip = props.icon === "clip";
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={props.label}
      testID={props.testID}
      disabled={props.off}
      accessibilityState={{ disabled: !!props.off }}
      onPress={props.onPress}
      style={[styles.button, clip && { backgroundColor: colors.sheet }]}
    >
      <Icon name={props.icon} size={20} color={props.off ? colors.muted : clip ? colors.accentInk : colors.text} />
      {props.count ? (
        <View style={[styles.badge, { backgroundColor: colors.accent, borderColor: colors.sheet }]}>
          <Text maxFontSizeMultiplier={1} style={[styles.count, { color: scheme === "dark" ? "#0F0F0F" : "#FFFFFF" }]}>
            {props.count}
          </Text>
        </View>
      ) : null}
    </Pressable>
  );
}
const styles = StyleSheet.create({
  button: { width: 44, height: 44, maxWidth: "100%", borderRadius: 10, alignItems: "center", justifyContent: "center" },
  badge: { position: "absolute", right: -2, top: -2, borderRadius: 20, borderWidth: 2, minWidth: 22, paddingHorizontal: 3 },
  count: { textAlign: "center", fontFamily: MONO, fontWeight: "600", fontSize: 12, lineHeight: 18 },
});
