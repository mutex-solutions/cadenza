import { useEffect, useRef, type ReactNode } from "react";
import { BackHandler, Keyboard, Platform, ScrollView, StyleSheet, TextInput, View, type ScrollViewInstance } from "react-native";
import { AboveKeyboard } from "../../ui/AboveKeyboard";
import { Text } from "../../ui/Text";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { MONO, useTheme } from "../../theme";
import { ScreenBar } from "../settings/ScreenBar";

/** One step of connecting a server: the bar with Back, then a form-wide column that scrolls above the keyboard. */
export function StepScreen(props: {
  title: string;
  onBack: () => void;
  note?: string;
  children?: ReactNode;
  /** The field and its button, below the children: both stay in sight while somebody types. */
  form?: ReactNode;
}) {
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
  const scroll = useRef<ScrollViewInstance>(null);
  const tall = useRef({ view: 0, content: 0, form: 0 });
  // The phone brings only the field above the keyboard. Without room for the button too, the field goes first: the
  // keyboard has its own Go.
  const showForm = () => {
    const { view, content, form } = tall.current;
    if (!form || !TextInput.State.currentlyFocusedInput()) return;
    scroll.current?.scrollTo({ y: Math.max(0, Math.min(content - view, content - BELOW - form)), animated: true });
  };
  // iOS can scroll just the field into view after the list resizes. Bring its button back once the keyboard settles.
  useEffect(() => {
    if (Platform.OS !== "ios") return;
    const sub = Keyboard.addListener("keyboardDidShow", showForm);
    return () => sub.remove();
  });
  return (
    <AboveKeyboard>
      <ScreenBar title={props.title} onBack={props.onBack} />
      <ScrollView
        ref={scroll}
        testID="step"
        contentContainerStyle={styles.wrap}
        keyboardShouldPersistTaps="handled"
        onLayout={(e) => {
          tall.current.view = e.nativeEvent.layout.height;
          showForm();
        }}
        onContentSizeChange={(_, height) => {
          tall.current.content = height;
          showForm();
        }}
      >
        {props.note ? <Text style={[styles.note, { color: colors.text2 }]}>{props.note}</Text> : null}
        <View style={styles.body}>
          {props.children}
          {props.form ? (
            <View testID="step-form" style={styles.body} onLayout={(e) => (tall.current.form = e.nativeEvent.layout.height)}>
              {props.form}
            </View>
          ) : null}
        </View>
      </ScrollView>
    </AboveKeyboard>
  );
}

/** The room under the last button. */
const BELOW = 32;

const styles = StyleSheet.create({
  wrap: { padding: 14, paddingBottom: BELOW, gap: 16, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  note: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  body: { gap: 10 },
});
