import type { ReactNode } from "react";
import { Cell } from "./Cell";
import type { IconName } from "./icons";
import { SwitchCell } from "./SwitchCell";

/**
 * One row in a sheet's group: a menu item with its icon, a radio option (a
 * check when chosen) or a switch. Put them in a CellGroup.
 */
export function SheetItem(props: {
  label: string;
  hint?: string;
  icon?: IconName;
  onPress: () => void;
  kind?: "item" | "radio" | "switch";
  checked?: boolean;
  danger?: boolean;
  disabled?: boolean;
  /** One of the row above it: a mark before its words, and what a screen reader says for them. */
  inner?: { mark: ReactNode; label: string };
  /** What a screen reader says instead of the label and the hint. */
  said?: string;
  testID?: string;
}) {
  const kind = props.kind ?? "item";
  if (kind === "switch") {
    return (
      <SwitchCell
        testID={props.testID}
        title={props.label}
        sub={props.hint}
        icon={props.icon}
        value={!!props.checked}
        disabled={props.disabled}
        onChange={() => props.onPress()}
      />
    );
  }
  return (
    <Cell
      testID={props.testID}
      title={props.label}
      sub={props.hint}
      icon={props.icon}
      left={props.inner?.mark}
      inner={!!props.inner}
      accessibilityLabel={props.said ?? props.inner?.label}
      role={kind === "radio" ? "radio" : "menuitem"}
      checked={kind === "radio" ? !!props.checked : undefined}
      tone={props.danger ? "danger" : undefined}
      disabled={props.disabled}
      onPress={props.onPress}
    />
  );
}
