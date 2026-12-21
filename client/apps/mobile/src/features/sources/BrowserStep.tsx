import { S } from "@cadenza/strings";
import { Message } from "../../ui/Message";
import { TextLink } from "../../ui/TextLink";
import { CardButton } from "../artifact/CardButton";
import { StepScreen } from "./StepScreen";

/** A Public mode server's next step: sign in in the browser, with an emailed code when the server sends them, or with a code from a signed-in device. */
export function BrowserStep(props: {
  host: string;
  /** The heading: "Sign in or create an account" on a server with open sign-up. */
  title?: string;
  busy: boolean;
  error?: string;
  warning?: string;
  onContinue: () => void;
  onBack: () => void;
  /** Set when the server also takes its owner password. */
  onPassword?: () => void;
  /** Set when the server emails sign-in codes. */
  onEmail?: () => void;
  /** Sign in with a code a device already signed in to the account approves. */
  onCode?: () => void;
}) {
  return (
    <StepScreen title={props.title ?? S.onboarding.signInTo(props.host)} onBack={props.onBack} note={S.onboarding.browserNote(props.host)}>
      {props.warning ? <Message>{props.warning}</Message> : null}
      {props.error ? <Message kind="error">{props.error}</Message> : null}
      <CardButton testID="signin-browser" label={S.onboarding.continue} primary busy={props.busy} onPress={props.onContinue} />
      {props.onEmail ? <TextLink testID="use-email" label={S.onboarding.useEmailCode} onPress={props.onEmail} /> : null}
      {props.onCode ? <TextLink testID="use-device-code" label={S.onboarding.useDeviceCode} onPress={props.onCode} /> : null}
      {props.onPassword ? <TextLink testID="use-password" label={S.onboarding.usePassword} onPress={props.onPassword} /> : null}
    </StepScreen>
  );
}
