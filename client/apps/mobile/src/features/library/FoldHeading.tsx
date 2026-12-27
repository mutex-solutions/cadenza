import type { ReactNode } from "react";
import { Pressable, StyleSheet, View, type StyleProp, type ViewStyle } from "react-native";
import { useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";

/** A heading whose whole line folds and opens what is under it; without onPress it is a plain heading. */
export function FoldHeading(props: {
  label: string;
  open?: boolean;
  onPress?: () => void;
  testID?: string;
  style?: StyleProp<ViewStyle>;
  children: ReactNode;
}) {
  const { colors } = useTheme();
  if (!props.onPress) {
    return (
      <View style={props.style} accessible accessibilityRole="header" accessibilityLabel={props.label}>
        {props.children}
      </View>
    );
  }
  return (
    <Pressable
      testID={props.testID}
      // Still a heading, so a screen reader can go from group to group; the state and hint say it folds.
      accessibilityRole="header"
      accessibilityLabel={props.label}
      accessibilityState={{ expanded: !!props.open }}
      accessibilityHint={props.open ? "Tap to collapse" : "Tap to expand"}
      onPress={props.onPress}
      style={({ pressed }) => [props.style, styles.tap, pressed && styles.pressed]}
    >
      <Icon name={props.open ? "down" : "chev"} size={16} color={colors.muted} />
      {props.children}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  tap: { minHeight: 48 },
  pressed: { opacity: 0.6 },
});
