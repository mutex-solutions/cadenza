import { useEffect, useState } from "react";
import { CODE_LENGTH, codeDigits, codeSentTo, looksLikeEmail, resendLabel } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { errorText } from "../../context";
import { Field } from "../../ui/Field";
import { Message } from "../../ui/Message";
import { TextLink } from "../../ui/TextLink";
import { CardButton } from "../artifact/CardButton";
import { StepScreen } from "./StepScreen";
import { TermsLine } from "./TermsLine";

/** A code the server emailed: the attempt it is for, and when it may be sent again. */
export interface CodeSent {
  attempt: string;
  resendIn: number;
}

/** Whole seconds left until the clock reaches until (ms), ticking once a second. */
function useSecondsUntil(until: number): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    setNow(Date.now());
    const t = setInterval(() => {
      const at = Date.now();
      setNow(at);
      if (at >= until) clearInterval(t);
    }, 1000);
    return () => clearInterval(t);
  }, [until]);
  return Math.max(0, Math.ceil((until - now) / 1000));
}

/**
 * Sign in with an emailed code, all in the app (no browser, no app link):
 * the email address, then "Enter the code we sent to …" with Resend after
 * its countdown and Use a different email. The code works only with the
 * attempt this app was given.
 */
export function EmailCodeStep(props: {
  host: string;
  /** The heading when it isn't the usual one, e.g. "Sign in or create an account". */
  title?: string;
  /** Open sign-up with terms: continuing accepts them. */
  terms?: { version: string; url: string };
  busy: boolean;
  error?: string;
  /** Resolves null when the code step can't go on (the screen moves elsewhere). */
  onSend: (email: string) => Promise<CodeSent | null>;
  onSubmit: (attempt: string, code: string) => void;
  onBack: () => void;
}) {
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState<(CodeSent & { resendAt: number }) | null>(null);
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState("");
  const left = useSecondsUntil(sent?.resendAt ?? 0);

  const send = async () => {
    if (!looksLikeEmail(email)) return setSendError(S.onboarding.badEmail);
    setSendError("");
    setSending(true);
    try {
      const out = await props.onSend(email.trim());
      if (!out) return;
      setSent({ ...out, resendAt: Date.now() + out.resendIn * 1000 });
      setCode("");
    } catch (err) {
      setSendError(errorText(err));
    } finally {
      setSending(false);
    }
  };

  if (!sent) {
    return (
      <StepScreen title={props.title ?? S.onboarding.emailTitle} onBack={props.onBack} note={S.onboarding.emailNote(props.host)}>
        <Field
          testID="code-email"
          label={S.onboarding.email}
          value={email}
          onChangeText={setEmail}
          autoCapitalize="none"
          autoComplete="email"
          keyboardType="email-address"
          returnKeyType="send"
          onSubmitEditing={() => void send()}
          error={sendError}
        />
        {props.terms ? <TermsLine url={props.terms.url} /> : null}
        <CardButton testID="send-code" label={S.onboarding.sendCode} primary busy={sending} onPress={() => void send()} />
      </StepScreen>
    );
  }
  const full = code.length === CODE_LENGTH;
  return (
    <StepScreen title={S.onboarding.emailTitle} onBack={props.onBack} note={codeSentTo(email)}>
      <Field
        testID="email-code"
        label={S.onboarding.code}
        value={code}
        onChangeText={(t) => setCode(codeDigits(t))}
        keyboardType="number-pad"
        textContentType="oneTimeCode"
        autoComplete="one-time-code"
        maxLength={CODE_LENGTH + 2}
        returnKeyType="go"
        onSubmitEditing={() => full && props.onSubmit(sent.attempt, code)}
        error={props.error || sendError}
      />
      <Message>{S.onboarding.codeNote}</Message>
      <CardButton
        testID="code-signin"
        label={S.account.signIn}
        primary
        busy={props.busy}
        disabled={!full}
        onPress={() => props.onSubmit(sent.attempt, code)}
      />
      {left > 0 || sending ? (
        <Message>{resendLabel(left)}</Message>
      ) : (
        <TextLink testID="resend-code" label={resendLabel(0)} onPress={() => void send()} />
      )}
      <TextLink
        testID="other-email"
        label={S.onboarding.otherEmail}
        onPress={() => {
          setSent(null);
          setCode("");
        }}
      />
    </StepScreen>
  );
}
