import type { ReactNode } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import type { IconName } from "./icons";

/** One cell in a group: a title, a muted line under it, and a control or value on the right; pressable with onPress. */
export function Cell(props: {
  title: string;
  sub?: ReactNode;
  /** The sub line in mono, e.g. an address. */
  subMono?: boolean;
  icon?: IconName;
  /** Anything else on the left: a status dot, initials. */
  left?: ReactNode;
  right?: ReactNode;
  chevron?: boolean;
  onPress?: () => void;
  tone?: "add" | "danger" | "ink";
  /** A selected radio cell: a check on the right in the accent. */
  checked?: boolean;
  role?: "button" | "radio" | "menuitem" | "text";
  disabled?: boolean;
  accessibilityLabel?: string;
  /** Buttons inside a pressable cell, offered to screen readers as actions: they can't focus a button inside one. */
  actions?: { label: string; onPress: () => void }[];
  testID?: string;
}) {
  const { colors } = useTheme();
  const color = props.tone === "add" ? colors.accentInk : props.tone === "danger" ? colors.danger : colors.text;
  const iconColor = props.tone === "add" ? colors.accentInk : props.tone === "danger" ? colors.danger : colors.text2;
  const sub = typeof props.sub === "string" ? <Text style={[styles.sub, { color: colors.muted }]}>{props.sub}</Text> : props.sub;
  // A screen reader reads a group as one block unless each row's text is a stop of its own, before the row's button.
  const ownStop = !props.onPress && props.role !== "text";
  const body = (
    <>
      {props.icon ? <Icon name={props.icon} size={20} color={iconColor} /> : null}
      {props.left}
      <View style={styles.tx} accessible={ownStop || undefined} accessibilityLabel={ownStop ? props.accessibilityLabel : undefined}>
        <Text style={[styles.title, { color }, props.tone === "add" && styles.add]}>{props.title}</Text>
        {sub}
      </View>
      {props.right}
      {props.checked ? <Icon name="check" size={20} color={colors.accent} strokeWidth={2.2} /> : null}
      {props.chevron ? <Icon name="chev" size={18} color={colors.lineStrong} /> : null}
    </>
  );
  if (!props.onPress) {
    return (
      <View
        testID={props.testID}
        style={styles.cell}
        accessible={!ownStop}
        accessibilityLabel={ownStop ? undefined : props.accessibilityLabel}
      >
        {body}
      </View>
    );
  }
  const role = props.role ?? "button";
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole={role === "text" ? "button" : role}
      accessibilityLabel={props.accessibilityLabel ?? (typeof props.sub === "string" ? `${props.title}, ${props.sub}` : props.title)}
      accessibilityState={role === "radio" ? { checked: !!props.checked, disabled: !!props.disabled } : { disabled: !!props.disabled }}
      accessibilityActions={props.actions?.map((a) => ({ name: a.label, label: a.label }))}
      onAccessibilityAction={(e) => props.actions?.find((a) => a.label === e.nativeEvent.actionName)?.onPress()}
      disabled={props.disabled}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.cell,
        { backgroundColor: pressed ? colors.sheet2 : "transparent", opacity: props.disabled ? 0.5 : 1 },
      ]}
    >
      {body}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  cell: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 54, paddingVertical: 10, paddingHorizontal: 16 },
  tx: { flex: 1, minWidth: 0 },
  title: { fontFamily: MONO, fontSize: 16, lineHeight: 24 },
  add: { fontWeight: "600" },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginTop: 1 },
});
