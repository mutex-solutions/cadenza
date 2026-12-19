import { Pressable, StyleSheet } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import type { IconName } from "./icons";

/** A 44 pt round tap target with an icon (the mock's `.ibtn`); the label is what screen readers say. */
export function IconButton(props: { icon: IconName; label: string; onPress: () => void; badge?: number; testID?: string }) {
  const { colors } = useTheme();
  const label = props.badge ? `${props.label}, ${props.badge} need${props.badge === 1 ? "s" : ""} you` : props.label;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={label}
      onPress={props.onPress}
      hitSlop={4}
      style={({ pressed }) => [
        styles.btn,
        { backgroundColor: pressed ? colors.surface : "transparent", transform: [{ scale: pressed ? 0.92 : 1 }] },
      ]}
    >
      <Icon name={props.icon} size={22} color={colors.text} />
      {props.badge ? <Text style={[styles.badge, { color: colors.accentText, backgroundColor: colors.accent }]}>{props.badge}</Text> : null}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  btn: {
    minWidth: 44,
    height: 44,
    borderRadius: 22,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: 4,
    paddingHorizontal: 11,
  },
  badge: {
    fontFamily: MONO,
    fontSize: 11.5,
    fontWeight: "600",
    minWidth: 20,
    height: 20,
    lineHeight: 20,
    borderRadius: 10,
    textAlign: "center",
    paddingHorizontal: 6,
    overflow: "hidden",
  },
});
