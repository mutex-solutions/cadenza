import type { ReactNode } from "react";
import { KeyboardAvoidingView, Platform, ScrollView, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { MONO, useTheme } from "../../theme";
import { ScreenBar } from "../settings/ScreenBar";

/**
 * One step of connecting a server: the screen bar with Back and the step's
 * name, then a column no wider than a form, that scrolls above the keyboard.
 */
export function StepScreen(props: { title: string; onBack: () => void; note?: string; children: ReactNode }) {
  const { colors } = useTheme();
  return (
    <KeyboardAvoidingView behavior={Platform.OS === "ios" ? "padding" : "height"} style={[styles.fill, { backgroundColor: colors.bg }]}>
      <ScreenBar title={props.title} onBack={props.onBack} />
      <ScrollView contentContainerStyle={styles.wrap} keyboardShouldPersistTaps="handled">
        {props.note ? <Text style={[styles.note, { color: colors.text2 }]}>{props.note}</Text> : null}
        <View style={styles.body}>{props.children}</View>
      </ScrollView>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  wrap: { padding: 14, paddingBottom: 32, gap: 16, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  note: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  body: { gap: 10 },
});
