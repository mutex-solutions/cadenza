import { S } from "@cadenza/strings";
import { Message } from "../../ui/Message";
import { TextLink } from "../../ui/TextLink";
import { CardButton } from "../artifact/CardButton";
import { StepScreen } from "./StepScreen";

/**
 * A Public mode server's next step (R43, R51): Continue opens the server's
 * own sign-in page in the browser (passkey, email link, SSO), which comes
 * back to the app.
 */
export function BrowserStep(props: {
  host: string;
  busy: boolean;
  error?: string;
  warning?: string;
  onContinue: () => void;
  onBack: () => void;
  /** Set when the server also takes its owner password. */
  onPassword?: () => void;
}) {
  return (
    <StepScreen title={S.onboarding.signInTo(props.host)} onBack={props.onBack} note={S.onboarding.browserNote(props.host)}>
      {props.warning ? <Message>{props.warning}</Message> : null}
      {props.error ? <Message kind="error">{props.error}</Message> : null}
      <CardButton testID="signin-browser" label={S.onboarding.continue} primary busy={props.busy} onPress={props.onContinue} />
      {props.onPassword ? <TextLink testID="use-password" label={S.onboarding.usePassword} onPress={props.onPassword} /> : null}
    </StepScreen>
  );
}
