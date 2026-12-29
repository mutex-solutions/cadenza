import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { useSpokenOnIOS } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";

/** An empty or offline library: one bold line, what to do about it, and any buttons to do it with (children). */
export function EmptyState(props: { title: string; body?: string; tone?: "offline"; testID?: string; children?: ReactNode }) {
  const { colors } = useTheme();
  // A failure is said by request on Android too: TalkBack stays silent about a live view that has just been added.
  const failure = props.tone === "offline";
  useSpokenOnIOS([props.title, props.body].filter(Boolean).join(". "), failure);
  return (
    <View style={styles.wrap}>
      {/* Read as one. The buttons stay outside it: iOS can't focus a control inside an accessible view. */}
      <View testID={props.testID} style={styles.text} accessible accessibilityLiveRegion={failure ? "none" : "polite"}>
        <Text style={[styles.b, { color: failure ? colors.danger : colors.text }]}>{props.title}</Text>
        {props.body ? <Text style={[styles.span, { color: colors.text2 }]}>{props.body}</Text> : null}
      </View>
      {props.children}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { paddingVertical: 48, paddingHorizontal: 24, gap: 12 },
  text: { gap: 4 },
  b: { fontFamily: MONO, fontSize: 17, lineHeight: 24, fontWeight: "600" },
  span: { fontFamily: MONO, fontSize: 15, lineHeight: 22 },
});
