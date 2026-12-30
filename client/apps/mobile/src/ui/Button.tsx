import type { Ref } from "react";
import { ActivityIndicator, Pressable, StyleSheet, type HostInstance, type StyleProp, type ViewStyle } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme, type Colors } from "../theme";
import { Icon } from "./Icon";
import type { IconName } from "./icons";

type Kind = "primary" | "secondary" | "plain" | "danger" | "accent";

/**
 * The app's button: primary is ink (black in light, near-white in dark),
 * secondary a sheet with a strong ring, danger red, accent the pencil (only
 * where an agent waits on the answer). small is for cards.
 */
export function Button(props: {
  title: string;
  onPress: () => void;
  /** "plain" is the secondary look. */
  kind?: Kind;
  size?: "default" | "small";
  icon?: IconName;
  disabled?: boolean;
  busy?: boolean;
  grow?: boolean;
  wrap?: boolean;
  style?: StyleProp<ViewStyle>;
  accessibilityLabel?: string;
  testID?: string;
  ref?: Ref<HostInstance>;
}) {
  const { colors, scheme } = useTheme();
  const off = !!props.disabled || !!props.busy;
  const { bg, fg, ring } = buttonColors(colors, scheme, props.kind ?? "secondary", !!props.disabled);
  const small = props.size === "small";
  return (
    <Pressable
      ref={props.ref}
      testID={props.testID}
      accessibilityRole="button"
      // Named by its title even under the spinner. busy is always sent: Android only drops ", busy" from what it
      // reads out when the state says busy is false, not when the key is missing.
      accessibilityLabel={props.accessibilityLabel ?? props.title}
      accessibilityState={{ disabled: off, busy: !!props.busy }}
      disabled={off}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.base,
        small ? styles.small : styles.big,
        props.grow && styles.grow,
        { backgroundColor: bg, borderColor: ring ?? bg, transform: [{ scale: pressed ? 0.97 : 1 }] },
        props.style,
      ]}
    >
      {props.busy ? (
        <ActivityIndicator color={fg} />
      ) : (
        <>
          {props.icon ? <Icon name={props.icon} size={small ? 18 : 20} color={fg} /> : null}
          <Text numberOfLines={props.wrap ? undefined : 2} style={[small ? styles.smallText : styles.text, styles.center, { color: fg }]}>
            {props.title}
          </Text>
        </>
      )}
    </Pressable>
  );
}

/**
 * The fill, text and ring of a button kind.
 * @internal Exported for its tests.
 */
export function buttonColors(
  c: Colors,
  scheme: "light" | "dark",
  kind: Kind,
  disabled: boolean,
): { bg: string; fg: string; ring?: string } {
  const onColour = scheme === "dark" ? "#0F0F0F" : "#FFFFFF";
  if (disabled && kind !== "secondary" && kind !== "plain") return { bg: c.surface, fg: c.mutedOnFill };
  if (kind === "primary") return { bg: c.ink, fg: c.onInk };
  if (kind === "danger") return { bg: c.danger, fg: onColour };
  if (kind === "accent") return { bg: c.accent, fg: onColour };
  return { bg: c.sheet, fg: disabled ? c.muted : c.text, ring: c.lineStrong };
}

const styles = StyleSheet.create({
  base: { borderWidth: 1, flexDirection: "row", alignItems: "center", justifyContent: "center" },
  big: { minHeight: 50, paddingHorizontal: 18, borderRadius: 14, gap: 8 },
  small: { minHeight: 44, paddingHorizontal: 16, borderRadius: 12, gap: 6 },
  grow: { flexGrow: 1, flexShrink: 1 },
  center: { textAlign: "center", flexShrink: 1 },
  text: { fontFamily: MONO, fontSize: 16, fontWeight: "600" },
  smallText: { fontFamily: MONO, fontSize: 15, fontWeight: "600" },
});
