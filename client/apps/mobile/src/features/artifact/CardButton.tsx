import { Button } from "../../ui/Button";

/**
 * A button on an agent's request card (the mock's `.ask .send .btn`): the
 * pencil when it answers the agent, quiet otherwise; 44 pt, 12 pt corners.
 */
export function CardButton(props: {
  label: string;
  onPress: () => void;
  primary?: boolean;
  busy?: boolean;
  disabled?: boolean;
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
      onPress={props.onPress}
    />
  );
}
