import { useEffect, type ReactNode } from "react";
import { BackHandler, KeyboardAvoidingView, Platform, ScrollView, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { MONO, useTheme } from "../../theme";
import { ScreenBar } from "../settings/ScreenBar";

/** One step of connecting a server: the bar with Back, then a form-wide column that scrolls above the keyboard. */
export function StepScreen(props: { title: string; onBack: () => void; note?: string; children: ReactNode }) {
  const { colors } = useTheme();
  const { onBack } = props;
  // Android's Back goes one step back, as the bar's does. The phone asks the newest listener first, before the app's.
  useEffect(() => {
    const sub = BackHandler.addEventListener("hardwareBackPress", () => {
      onBack();
      return true;
    });
    return () => sub.remove();
  }, [onBack]);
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
