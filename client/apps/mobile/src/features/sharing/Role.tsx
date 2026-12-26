/** A person's role stays together at the right of every people row. */
import { StyleSheet } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

export function Role({ children }: { children: string }) {
  const { colors } = useTheme();
  // Broken in two, a 2x Android screen cut the second word off.
  return (
    <Text numberOfLines={1} style={[styles.role, { color: colors.text2 }]}>
      {children}
    </Text>
  );
}

const styles = StyleSheet.create({ role: { fontFamily: MONO, fontSize: 13, lineHeight: 18 } });
