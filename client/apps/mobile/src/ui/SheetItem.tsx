import { Cell } from "./Cell";
import type { IconName } from "./icons";
import { Switch } from "./Switch";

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
  testID?: string;
}) {
  const kind = props.kind ?? "item";
  if (kind === "switch") {
    return (
      <Cell
        testID={props.testID}
        title={props.label}
        sub={props.hint}
        icon={props.icon}
        right={
          <Switch
            label={props.hint ? `${props.label}, ${props.hint}` : props.label}
            value={!!props.checked}
            disabled={props.disabled}
            onChange={() => props.onPress()}
          />
        }
      />
    );
  }
  return (
    <Cell
      testID={props.testID}
      title={props.label}
      sub={props.hint}
      icon={props.icon}
      role={kind === "radio" ? "radio" : "menuitem"}
      checked={kind === "radio" ? !!props.checked : undefined}
      tone={props.danger ? "danger" : undefined}
      disabled={props.disabled}
      onPress={props.onPress}
    />
  );
}
