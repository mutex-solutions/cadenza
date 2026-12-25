import { Cell } from "./Cell";
import type { IconName } from "./icons";
import { SwitchTrack } from "./SwitchTrack";

/** A row with an on/off switch in a group. The whole row flips it, words included, and is read as one switch. */
export function SwitchCell(props: {
  title: string;
  sub?: string;
  icon?: IconName;
  /** What a screen reader says for the title, where the title alone doesn't say enough. */
  label?: string;
  value: boolean;
  onChange: (on: boolean) => void;
  disabled?: boolean;
  testID?: string;
}) {
  const label = props.label ?? props.title;
  return (
    <Cell
      testID={props.testID}
      role="switch"
      title={props.title}
      sub={props.sub}
      icon={props.icon}
      accessibilityLabel={props.sub ? `${label}, ${props.sub}` : label}
      checked={props.value}
      disabled={props.disabled}
      onPress={() => props.onChange(!props.value)}
      right={<SwitchTrack value={props.value} disabled={props.disabled} />}
    />
  );
}
