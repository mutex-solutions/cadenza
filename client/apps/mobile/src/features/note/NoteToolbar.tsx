import { useContext } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import type { NoteSelection, PageAction } from "@cadenza/note-editor/phone";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { Text, TypeContext } from "../../ui/Text";
import { useVeryLargeText } from "../../ui/useLargeText";
import { useOpeningTap } from "../../ui/useOpeningTap";

const TOOLS: { label: string; mark: string; action: PageAction }[] = [
  { label: "Checklist", mark: "☐", action: "checklist" },
  { label: "Bold", mark: "B", action: "bold" },
  { label: "Italic", mark: "I", action: "italic" },
  { label: "Table", mark: "▦", action: "table" },
  { label: "Undo", mark: "↶", action: "undo" },
  { label: "Redo", mark: "↷", action: "redo" },
];

/** The signs grow with the text up to here: larger they fit neither the height of a button nor side by side. */
const MOST = 1.8;

/**
 * The bar above the keyboard. On a checklist line it starts with a button that ticks the line: the keyboard on the
 * screen has no key for it.
 */
export function NoteToolbar(props: {
  task: NoteSelection["task"];
  /** The words at the caret are bold, or italic: only a screen reader is told, the words show it. */
  bold?: boolean;
  italic?: boolean;
  disabled: boolean;
  keyboardUp: boolean;
  onAction: (action: PageAction) => void;
  /** Absent for a note that can't take files. */
  onPhoto?: () => void;
  onAttach?: () => void;
}) {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  const scale = useContext(TypeContext).scale;
  const most = useVeryLargeText() ? MOST / scale : undefined;
  const off = props.disabled;
  const on = (a: PageAction) => (a === "bold" || a === "italic" ? !!props[a] : undefined);
  // Tick comes into Checklist's place, and becomes Untick: the second tap of a double tap presses neither.
  const opening = useOpeningTap(props.task);
  return (
    <View
      {...opening}
      testID={props.keyboardUp ? "note-toolbar-on-keyboard" : "note-toolbar"}
      style={[
        styles.bar,
        { backgroundColor: colors.sheet, borderTopColor: colors.line, paddingBottom: props.keyboardUp ? 8 : 8 + insets.bottom },
      ]}
    >
      {props.task ? (
        <Pressable
          testID="note-tick"
          accessibilityRole="button"
          accessibilityLabel={props.task === "done" ? "Untick" : "Tick"}
          accessibilityState={{ disabled: off }}
          disabled={off}
          onPress={() => props.onAction("tick")}
          style={[styles.tick, { backgroundColor: colors.accentSoft }]}
        >
          <Icon name="check" size={16} color={colors.accentInk} />
          <Text maxFontSizeMultiplier={most} style={[styles.tickText, { color: colors.accentInk }]}>
            {props.task === "done" ? "Untick" : "Tick"}
          </Text>
        </Pressable>
      ) : null}
      {TOOLS.map((t) => (
        <Pressable
          key={t.label}
          accessibilityRole="button"
          accessibilityLabel={t.label}
          accessibilityState={{ disabled: off, selected: on(t.action) }}
          disabled={off}
          onPress={() => props.onAction(t.action)}
          style={({ pressed }) => [styles.tb, pressed && { backgroundColor: colors.surface }]}
        >
          <Text maxFontSizeMultiplier={most} style={[styles.mark, { color: off ? colors.muted : colors.text }]}>
            {t.mark}
          </Text>
        </Pressable>
      ))}
      <View style={styles.fill} />
      {props.onPhoto ? (
        <Pressable accessibilityRole="button" accessibilityLabel="Take a photo" disabled={off} onPress={props.onPhoto} style={styles.tb}>
          <Icon name="camera" size={20} color={colors.text} />
        </Pressable>
      ) : null}
      {props.onAttach ? (
        <Pressable
          testID="note-attach"
          accessibilityRole="button"
          accessibilityLabel="Attach files"
          disabled={off}
          onPress={props.onAttach}
          style={styles.tb}
        >
          <Icon name="clip" size={20} color={colors.text} />
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", alignItems: "center", paddingTop: 8, paddingHorizontal: 4, borderTopWidth: StyleSheet.hairlineWidth },
  fill: { flex: 1 },
  tb: { flexShrink: 1, minWidth: 36, height: 44, paddingHorizontal: 4, alignItems: "center", justifyContent: "center", borderRadius: 10 },
  mark: { fontFamily: MONO, fontSize: 17, fontWeight: "700" },
  tick: { flexDirection: "row", alignItems: "center", gap: 4, height: 36, paddingHorizontal: 10, borderRadius: 18, marginHorizontal: 4 },
  tickText: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
});
