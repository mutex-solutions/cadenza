import { Button } from "../../ui/Button";

/** A button on an agent's request card: the pencil when it answers the agent, quiet otherwise. */
export function CardButton(props: {
  label: string;
  onPress: () => void;
  primary?: boolean;
  busy?: boolean;
  disabled?: boolean;
  /** Share the row with the other buttons, wrapping a long label, rather than pushing them off the card. */
  grow?: boolean;
  /** What a screen reader says, when the label alone doesn't tell it from its neighbours. */
  accessibilityLabel?: string;
  testID?: string;
}) {
  return (
    <Button
      testID={props.testID}
      title={props.label}
      kind={props.primary ? "accent" : "secondary"}
      size="small"
      busy={props.busy}
      disabled={props.disabled}
      grow={props.grow}
      accessibilityLabel={props.accessibilityLabel}
      onPress={props.onPress}
    />
  );
}
