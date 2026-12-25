import type { ReactNode } from "react";
import { Pressable, StyleSheet } from "react-native";
import { SwitchTrack } from "./SwitchTrack";

/** An on/off switch beside its words, read as a switch with its label; a tap on the words flips it too. */
export function Switch(props: { value: boolean; onChange: (on: boolean) => void; label: string; disabled?: boolean; children: ReactNode }) {
  return (
    <Pressable
      accessibilityRole="switch"
      accessibilityLabel={props.label}
      accessibilityState={{ checked: props.value, disabled: !!props.disabled }}
      disabled={props.disabled}
      onPress={() => props.onChange(!props.value)}
      style={styles.row}
    >
      {props.children}
      <SwitchTrack value={props.value} disabled={props.disabled} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 12 },
});
