import type { ReactNode } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import type { IconName } from "./icons";
import { Text } from "./Text";
import { useWholeWords } from "./wholeWords";
import { useLargeText, useTextScale } from "./useLargeText";

const ZERO = "\u200b";

/** An address or an email that breaks only after a dot or an @, and before the colon of its port. */
export const breaksAtDots = (address: string): string => address.replace(/[.@]/g, `$&${ZERO}`).replace(/:(?=\d)/g, `${ZERO}:`);

const spokenValue = (value: string | undefined) => value?.replaceAll(ZERO, "");

/**
 * A row of the settings: a name and, on the right, its value. With onPress it is a button; an arrow says it opens a page
 * or a sheet, `out` that it leaves the app. The value goes under the name where both do not fit.
 */
export function SettingRow(props: {
  title: string;
  hint?: string;
  value?: string;
  valueHint?: string;
  /** The value says something is wrong. */
  bad?: boolean;
  icon?: IconName;
  /** Instead of an icon: a server's dot. */
  left?: ReactNode;
  tone?: "add" | "danger";
  chevron?: boolean;
  out?: boolean;
  /** A field or a control instead of the value. */
  right?: ReactNode;
  disabled?: boolean;
  onPress?: () => void;
  /** What a screen reader says when the name and the value don't say enough. */
  label?: string;
  testID?: string;
}) {
  const { colors } = useTheme();
  const large = useLargeText();
  const scale = useTextScale();
  const color = props.tone === "add" ? colors.accentInk : props.tone === "danger" ? colors.danger : colors.text;
  const label = props.label ?? [props.title, props.hint, spokenValue(props.value), props.valueHint].filter(Boolean).join(", ");
  const end = props.value || props.right || props.chevron || props.out;
  // As wide as the row: a title with no room beside its value goes on a line of its own, but an arrow alone stays beside it.
  const alone = !props.value && !props.right;
  const less = 2 * SIDE + (props.left ? 24 : 0) + (alone && end ? GAP + 18 * scale : 0);
  const { onLayout, maxFontSizeMultiplier, style } = useWholeWords(props.title, styles.title.fontSize, less);
  const body = (
    <>
      {/* Large words need the room. */}
      {props.icon && !large ? <Icon name={props.icon} color={props.bad ? colors.danger : colors.text2} /> : null}
      {props.left}
      <Text
        maxFontSizeMultiplier={maxFontSizeMultiplier}
        style={[styles.title, alone && styles.alone, { color }, props.tone === "add" && styles.strong, style]}
      >
        {props.hint ? (
          <>
            {props.title}
            <Text style={[styles.hint, { color: colors.muted }]}>{`\n${props.hint}`}</Text>
          </>
        ) : (
          props.title
        )}
      </Text>
      {end ? (
        <View style={styles.end}>
          {props.value ? (
            <Text style={[styles.value, { color: props.bad ? colors.danger : colors.muted }, props.bad && styles.strong]}>
              {props.valueHint ? (
                <>
                  {props.value}
                  <Text style={styles.hint}>{`\n${props.valueHint}`}</Text>
                </>
              ) : (
                props.value
              )}
            </Text>
          ) : null}
          {props.right}
          {props.out ? <Icon name="out" size={18 * scale} color={colors.muted} /> : null}
          {props.chevron ? <Icon name="chev" size={18 * scale} color={colors.muted} /> : null}
        </View>
      ) : null}
    </>
  );
  if (!props.onPress) {
    return (
      <View
        testID={props.testID}
        onLayout={onLayout}
        style={[styles.row, !!props.right && styles.field]}
        accessible={!props.right}
        accessibilityLabel={props.right ? undefined : label}
      >
        {body}
      </View>
    );
  }
  const disabled = !!props.disabled;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled }}
      disabled={disabled}
      onPress={props.onPress}
      onLayout={onLayout}
      style={({ pressed }) => [styles.row, { backgroundColor: pressed ? colors.sheet2 : "transparent", opacity: disabled ? 0.5 : 1 }]}
    >
      {body}
    </Pressable>
  );
}

/** The room at a row's sides, and between its parts. */
const SIDE = 16;
const GAP = 10;

const styles = StyleSheet.create({
  row: {
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    // A row that may wrap keeps its line at the top of its least height without this.
    alignContent: "center",
    columnGap: GAP,
    rowGap: 4,
    minHeight: 50,
    paddingVertical: 8,
    paddingHorizontal: SIDE,
  },
  /** A field is tall enough itself. */
  field: { paddingVertical: 3 },
  title: { flexGrow: 1, flexShrink: 1, maxWidth: "100%", fontFamily: MONO, fontSize: 16, lineHeight: 22 },
  /** Beside an arrow alone a long name breaks: the arrow stays at its side. */
  alone: { flexBasis: 0 },
  strong: { fontWeight: "600" },
  end: { flexDirection: "row", alignItems: "center", gap: 6, marginLeft: "auto", maxWidth: "100%", flexShrink: 1 },
  hint: { fontFamily: MONO, fontWeight: "400", fontSize: 13, lineHeight: 18 },
  value: { fontFamily: MONO, fontSize: 15, lineHeight: 21, textAlign: "right", flexShrink: 1 },
});
