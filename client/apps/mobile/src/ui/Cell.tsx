import type { ReactElement, ReactNode } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { Title } from "./Title";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import type { IconName } from "./icons";
import { readRole } from "./readRole";
import { useLargeText } from "./useLargeText";

/** One cell in a group: a title, a muted line under it, and a control or value on the right; pressable with onPress. */
export function Cell(props: {
  title: string | ReactElement;
  /** Cuts a long title with "…": in a list of one line each. */
  oneLine?: boolean;
  titleLines?: number;
  sub?: ReactNode;
  /** Cuts a long sub line after so many lines; not with large text. */
  subLines?: number;
  /** The sub line in mono, e.g. an address. */
  subMono?: boolean;
  icon?: IconName;
  /** Anything else on the left: a status dot, initials. */
  left?: ReactNode;
  right?: ReactNode;
  chevron?: boolean;
  /** One of the row above it: lower, and further in. */
  inner?: boolean;
  onPress?: () => void;
  tone?: "add" | "danger" | "ink";
  /** A selected radio cell: a check on the right in the accent. On a switch cell: on. */
  checked?: boolean;
  role?: "button" | "radio" | "switch" | "menuitem" | "text";
  disabled?: boolean;
  accessibilityLabel?: string;
  /** Buttons inside a pressable cell, offered to screen readers as actions: they can't focus a button inside one. */
  actions?: { label: string; onPress: () => void }[];
  testID?: string;
}) {
  const { colors } = useTheme();
  // With large text the words get the whole line, and what stands beside them goes under them where both do not fit.
  const large = useLargeText();
  const color = props.tone === "add" ? colors.accentInk : props.tone === "danger" ? colors.danger : colors.text;
  const iconColor = props.tone === "add" ? colors.accentInk : props.tone === "danger" ? colors.danger : colors.text2;
  const sub =
    typeof props.sub === "string" ? (
      <Text numberOfLines={large ? undefined : props.subLines} style={[styles.sub, { color: colors.muted }]}>
        {props.sub}
      </Text>
    ) : (
      props.sub
    );
  // A screen reader reads a group as one block unless each row's text is a stop of its own, before the row's button.
  const ownStop = !props.onPress && props.role !== "text";
  const check = props.checked && props.role !== "switch";
  const end =
    props.right || check || props.chevron ? (
      <>
        {props.right}
        {check ? <Icon name="check" size={20} color={colors.accent} strokeWidth={2.2} /> : null}
        {props.chevron ? <Icon name="chev" size={18} color={colors.lineStrong} /> : null}
      </>
    ) : null;
  const body = (
    <>
      {props.icon ? <Icon name={props.icon} size={20} color={iconColor} /> : null}
      {props.left}
      <View
        style={[styles.tx, large && (props.inner ? styles.txInner : styles.txLarge)]}
        accessible={ownStop || undefined}
        accessibilityLabel={ownStop ? props.accessibilityLabel : undefined}
      >
        <Title numberOfLines={props.oneLine ? 1 : props.titleLines} style={[styles.title, { color }, props.tone === "add" && styles.add]}>
          {props.title}
        </Title>
        {sub}
      </View>
      {large && end ? <View style={styles.end}>{end}</View> : end}
    </>
  );
  if (!props.onPress) {
    return (
      <View
        testID={props.testID}
        style={[styles.cell, large && styles.wrap]}
        accessible={!ownStop}
        accessibilityLabel={ownStop ? undefined : props.accessibilityLabel}
      >
        {body}
      </View>
    );
  }
  const role = props.role ?? "button";
  const label =
    typeof props.title === "string" ? (typeof props.sub === "string" ? `${props.title}, ${props.sub}` : props.title) : undefined;
  const disabled = !!props.disabled;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole={role === "text" ? "button" : readRole(role)}
      accessibilityLabel={props.accessibilityLabel ?? label}
      accessibilityState={role === "radio" || role === "switch" ? { checked: !!props.checked, disabled } : { disabled }}
      accessibilityActions={props.actions?.map((a) => ({ name: a.label, label: a.label }))}
      onAccessibilityAction={(e) => props.actions?.find((a) => a.label === e.nativeEvent.actionName)?.onPress()}
      disabled={disabled}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.cell,
        props.inner && styles.inner,
        large && styles.wrap,
        // A switch dims by itself: its words stay readable while a change is saved.
        { backgroundColor: pressed ? colors.sheet2 : "transparent", opacity: disabled && role !== "switch" ? 0.5 : 1 },
      ]}
    >
      {body}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  cell: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 54, paddingVertical: 10, paddingHorizontal: 16 },
  inner: { minHeight: 48, paddingLeft: 32 },
  wrap: { flexWrap: "wrap" },
  tx: { flex: 1, minWidth: 0 },
  txLarge: { flexBasis: 220 },
  // There is less room beside the words: the check still stands at their right.
  txInner: { flexBasis: 160 },
  end: { flexShrink: 1, flexDirection: "row", alignItems: "center", gap: 12, marginLeft: "auto" },
  title: { fontFamily: MONO, fontSize: 16, lineHeight: 24 },
  add: { fontWeight: "600" },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginTop: 1 },
});
