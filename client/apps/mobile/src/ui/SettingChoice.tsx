import type { ReactNode } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../theme";
import { CellGroup } from "./CellGroup";
import { Icon } from "./Icon";
import type { IconName } from "./icons";
import { SwitchTrack } from "./SwitchTrack";
import { Text } from "./Text";
import { Title } from "./Title";
import { useLargeText } from "./useLargeText";

interface Choice {
  title: string;
  sub?: string;
  /** On the right, before the control. */
  says?: string;
  icon?: IconName;
  /** What a screen reader says for it, when the title doesn't say enough. */
  label?: string;
  disabled?: boolean;
  testID?: string;
}

/** The control stands on the right beside its words, however long they are and however large. */
function ChoiceRow(props: Choice & { role: "radio" | "switch"; checked: boolean; onPress: () => void; children: ReactNode }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const disabled = !!props.disabled;
  // Why it is locked stays as readable as any line.
  const dim = disabled && styles.dim;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole={props.role}
      accessibilityLabel={props.label ?? [props.title, props.says, props.sub].filter(Boolean).join(". ")}
      accessibilityState={{ checked: props.checked, disabled }}
      disabled={disabled}
      onPress={props.onPress}
      style={({ pressed }) => [styles.row, { backgroundColor: pressed ? colors.sheet2 : "transparent" }]}
    >
      {props.icon && !large ? <Icon name={props.icon} color={disabled ? colors.muted : colors.text2} /> : null}
      <View style={styles.words}>
        <Title style={[styles.title, { color: colors.text }, dim]}>{props.title}</Title>
        {props.sub ? <Text style={[styles.sub, { color: colors.muted }]}>{props.sub}</Text> : null}
      </View>
      {props.says ? <Text style={[styles.says, { color: colors.muted }, dim]}>{props.says}</Text> : null}
      <View style={dim}>{props.children}</View>
    </Pressable>
  );
}

/** A switch of the settings: the whole row flips it. */
export function SettingSwitch(props: Choice & { value: boolean; onChange: (on: boolean) => void }) {
  return (
    <ChoiceRow {...props} role="switch" checked={props.value} onPress={() => props.onChange(!props.value)}>
      <SwitchTrack value={props.value} />
    </ChoiceRow>
  );
}

/** One of several choices. A press on the chosen one changes nothing. Put them in a RadioGroup. */
export function SettingRadio(props: Choice & { checked: boolean; onPick: () => void }) {
  const { colors } = useTheme();
  return (
    <ChoiceRow {...props} role="radio" onPress={() => !props.checked && props.onPick()}>
      <View style={[styles.ring, { borderColor: props.checked ? colors.accent : colors.edge }]}>
        {props.checked ? <View style={[styles.dot, { backgroundColor: colors.accent }]} /> : null}
      </View>
    </ChoiceRow>
  );
}

/** Radios in one group, named for a screen reader. */
export function RadioGroup(props: { name: string; children: ReactNode; testID?: string }) {
  return (
    <View accessibilityRole="radiogroup" accessibilityLabel={props.name} testID={props.testID}>
      <CellGroup>{props.children}</CellGroup>
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 10, minHeight: 50, paddingVertical: 8, paddingHorizontal: 16 },
  words: { flex: 1, minWidth: 0 },
  title: { fontFamily: MONO, fontSize: 16, lineHeight: 22 },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginTop: 1 },
  says: { fontFamily: MONO, fontSize: 15, lineHeight: 21, textAlign: "right", flexShrink: 1 },
  dim: { opacity: 0.5 },
  ring: { width: 24, height: 24, borderRadius: 12, borderWidth: 2, alignItems: "center", justifyContent: "center" },
  dot: { width: 12, height: 12, borderRadius: 6 },
});
