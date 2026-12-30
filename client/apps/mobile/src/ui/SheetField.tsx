import { useRef, useState, type ComponentProps, type ComponentRef } from "react";
import { Platform, StyleSheet, type TextLayoutEvent, View, type TextInput } from "react-native";
import { Field, fieldStyles } from "./Field";
import { useSheetScroll } from "./sheetScroll";
import { Text } from "./Text";
import { useTextScale, useVeryLargeText } from "./useLargeText";

/** A line and the edge under it take about this much at 100 % text. */
const LINE = 34;

/**
 * A Field in a Sheet. The line you write in comes into sight when you start, and stays there as the field grows: with
 * large text what is above it fills the sheet, and the field alone can be taller than the sheet beside the keyboard.
 */
export function SheetField(props: Omit<ComponentProps<typeof Field>, "ref">) {
  const show = useSheetScroll();
  const field = useRef<ComponentRef<typeof View>>(null);
  if (useVeryLargeText() || props.multiline) return <WritingField {...props} />;
  return (
    <View ref={field} collapsable={false}>
      <Field
        {...props}
        onFocus={(e) => {
          show(field.current);
          props.onFocus?.(e);
        }}
      />
    </View>
  );
}

function WritingField(props: Omit<ComponentProps<typeof Field>, "ref">) {
  const show = useSheetScroll();
  const input = useRef<ComponentRef<typeof TextInput>>(null);
  const writing = useRef(false);
  const line = useTextScale() * LINE;
  const text = props.value ?? "";
  // Where you write, when that is not after the last word.
  const [caret, setCaret] = useState<number>();
  const inside = props.multiline && caret !== undefined && caret < text.length;
  // How far down the field the words up to there reach.
  const reach = useRef<number>(undefined);
  const lines = useRef<TextLayoutEvent["nativeEvent"]["lines"]>([]);
  if (!inside) {
    reach.current = undefined;
    lines.current = [];
  }
  const bring = (at = caret) => {
    if (writing.current)
      show(input.current, (height) => ({
        y: Math.max(0, Math.min(height, reach.current === undefined ? height : reach.current - below(lines.current, at)) - line),
        height: Math.min(line, height),
      }));
  };
  return (
    <View collapsable={false}>
      <Field
        {...props}
        ref={input}
        onFocus={(e) => {
          writing.current = true;
          bring();
          props.onFocus?.(e);
        }}
        onBlur={(e) => {
          writing.current = false;
          props.onBlur?.(e);
        }}
        onContentSizeChange={(e) => {
          bring();
          props.onContentSizeChange?.(e);
        }}
        onSelectionChange={(e) => {
          const { end } = e.nativeEvent.selection;
          if (end >= text.length) reach.current = undefined;
          setCaret(end);
          bring(end);
          props.onSelectionChange?.(e);
        }}
      />
      {inside ? (
        <Text
          testID="field-reach"
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
          onTextLayout={
            Platform.OS === "android"
              ? (e) => {
                  lines.current = e.nativeEvent.lines;
                  bring();
                }
              : undefined
          }
          onLayout={(e) => {
            reach.current = e.nativeEvent.layout.height;
            bring();
          }}
          style={[fieldStyles.input, props.style, styles.reach]}
        >
          {upTo(text, caret)}
        </Text>
      ) : null}
    </View>
  );
}

/** A word can itself wrap. Keep its breaks even when the caret moves within it without another layout. */
function below(lines: TextLayoutEvent["nativeEvent"]["lines"], at = 0) {
  let end = 0;
  for (const row of lines) {
    end += row.text.length;
    if (end > at) return (lines.at(-1)?.y ?? row.y) - row.y;
  }
  return 0;
}

/** The text up to the end of the word at the caret, for a word goes to the next line whole. The last letter has no width: a line just begun counts. */
const upTo = (text: string, caret: number) => `${text.slice(0, caret)}${/^\S*/.exec(text.slice(caret))?.[0] ?? ""}\u200b`;

const styles = StyleSheet.create({
  // Takes no room and no presses.
  reach: { position: "absolute", top: 0, left: 0, right: 0, minHeight: 0, opacity: 0, pointerEvents: "none" },
});
