import { StyleSheet } from "react-native";
import { MONO, useTheme } from "../theme";
import { RadioGroup, SettingRadio } from "./SettingChoice";
import { SettingSheet } from "./SettingSheet";
import { LiveText } from "./spoken";

/** The choices of a row, as a sheet: one press picks, and Done closes it. */
export function PickSheet<T extends string>(props: {
  visible: boolean;
  title: string;
  options: readonly { value: T; label: string; sub?: string }[];
  /** Undefined: nothing is chosen yet. */
  value: T | undefined;
  onPick: (value: T) => void;
  onClose: () => void;
  disabled?: boolean;
  error?: string;
  children?: React.ReactNode;
  testID?: string;
}) {
  const { colors } = useTheme();
  return (
    <SettingSheet visible={props.visible} title={props.title} onClose={props.onClose} testID={props.testID ?? "pick-sheet"}>
      <RadioGroup name={props.title}>
        {props.options.map((o) => (
          <SettingRadio
            key={o.value}
            title={o.label}
            sub={o.sub}
            checked={o.value === props.value}
            disabled={props.disabled}
            onPick={() => props.onPick(o.value)}
            testID={`pick-${o.value}`}
          />
        ))}
      </RadioGroup>
      {props.children}
      {props.error ? <LiveText style={[styles.error, { color: colors.danger }]}>{props.error}</LiveText> : null}
    </SettingSheet>
  );
}

const styles = StyleSheet.create({ error: { fontFamily: MONO, fontSize: 13, lineHeight: 20, paddingHorizontal: 4 } });
