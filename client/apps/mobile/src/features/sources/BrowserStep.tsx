import type { ReactNode } from "react";
import { S } from "@cadenza/strings";
import { Message } from "../../ui/Message";
import { TextLink } from "../../ui/TextLink";
import { CardButton } from "../artifact/CardButton";
import { StepScreen } from "./StepScreen";

/**
 * A Public mode server's next step. A server that emails codes leads with the code, which works for a new person too
 * and never leaves the app; the browser stays for passkeys and company sign-in, and a signed-in device can approve
 * this phone by code.
 */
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
  /** Shown above the ways to sign in: what else to use the source for. */
  extra?: ReactNode;
}) {
  const emailFirst = !!props.onEmail;
  return (
    <StepScreen
      title={props.title ?? S.onboarding.signInTo(props.host)}
      onBack={props.onBack}
      note={emailFirst ? S.onboarding.emailFirstNote(props.host) : S.onboarding.browserNote(props.host)}
    >
      {props.warning ? <Message>{props.warning}</Message> : null}
      {props.error ? <Message kind="error">{props.error}</Message> : null}
      {props.extra}
      {props.onEmail ? <CardButton testID="use-email" label={S.onboarding.useEmailCode} primary onPress={props.onEmail} /> : null}
      <CardButton
        testID="signin-browser"
        label={emailFirst ? S.onboarding.continueInBrowser : S.onboarding.continue}
        primary={!emailFirst}
        busy={props.busy}
        onPress={props.onContinue}
      />
      {props.onCode ? <TextLink testID="use-device-code" label={S.onboarding.useDeviceCode} onPress={props.onCode} /> : null}
      {props.onPassword ? <TextLink testID="use-password" label={S.onboarding.usePassword} onPress={props.onPassword} /> : null}
    </StepScreen>
  );
}
