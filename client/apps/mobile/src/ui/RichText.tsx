import type { ComponentProps } from "react";
import { Linking, StyleSheet } from "react-native";
import { textRuns } from "../lib/text";
import { MONO, useTheme } from "../theme";
import { Text } from "./Text";

/** The server's HTML of a short text, such as a question, as native text: bold, italic, code, and links that open. */
export function RichText({ html, ...props }: { html: string } & Omit<ComponentProps<typeof Text>, "children">) {
  const { colors } = useTheme();
  return (
    <Text {...props}>
      {textRuns(html).map((r, i) => {
        const { url } = r;
        if (!r.bold && !r.italic && !r.code && !url) return r.text;
        return (
          <Text
            key={i}
            style={[
              r.bold && styles.bold,
              r.italic && styles.italic,
              r.code && styles.code,
              url ? [styles.link, { color: colors.accentInk }] : null,
            ]}
            {...(url ? { accessibilityRole: "link" as const, onPress: () => void Linking.openURL(url) } : {})}
          >
            {r.text}
          </Text>
        );
      })}
    </Text>
  );
}

const styles = StyleSheet.create({
  bold: { fontWeight: "700" },
  italic: { fontStyle: "italic" },
  code: { fontFamily: MONO },
  link: { textDecorationLine: "underline" },
});
