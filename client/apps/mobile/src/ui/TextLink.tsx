import { Pressable, StyleSheet } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/** A quiet text button in the accent ink, centred, with a 44 pt tap target ("Do it later"). */
export function TextLink(props: { label: string; onPress: () => void; testID?: string }) {
  const { colors } = useTheme();
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      onPress={props.onPress}
      hitSlop={4}
      style={({ pressed }) => [styles.link, { opacity: pressed ? 0.6 : 1 }]}
    >
      <Text style={[styles.text, { color: colors.accentInk }]}>{props.label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  link: { minHeight: 44, minWidth: 44, alignSelf: "center", justifyContent: "center", paddingHorizontal: 12 },
  text: { fontFamily: MONO, fontSize: 14 },
});
