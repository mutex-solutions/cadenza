import type { ComponentProps } from "react";
import { StyleSheet } from "react-native";
import { Text } from "./Text";
import { useWholeWords } from "./wholeWords";

/**
 * A title: with the largest text it breaks between its words, not inside them. It has to be as wide as its place, not as
 * its words (flex: 1, or alone in a column). `words` names the title when more than it is drawn here.
 */
export function Title({ words, ...props }: ComponentProps<typeof Text> & { words?: string }) {
  const { children } = props;
  const title = words ?? (typeof children === "string" ? children : "");
  const { fontSize = 14, paddingHorizontal = 0 } = StyleSheet.flatten(props.style) ?? {};
  const whole = useWholeWords(title, fontSize, 2 * Number(paddingHorizontal));
  return <Text {...props} {...whole} style={[props.style, whole.style]} />;
}
