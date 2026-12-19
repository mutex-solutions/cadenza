import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { CODE_LENGTH, codeDigits, codeSentTo, resendLabel } from "@cadenza/app-state";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";

/** Counts down from seconds, once a second, to 0. */
function useCountdown(seconds: number, restart: unknown): number {
  const [left, setLeft] = useState(seconds);
  useEffect(() => {
    setLeft(seconds);
    if (seconds <= 0) return;
    const t = setInterval(() => setLeft((s) => (s <= 1 ? 0 : s - 1)), 1000);
    return () => clearInterval(t);
  }, [seconds, restart]);
  return left;
}

/**
 * "Enter the code we sent to …": one field for the emailed code (typed or
 * pasted whole), Resend once its countdown ends, and Use a different email.
 * children go above the button (the terms, on first run).
 */
export function CodeEntry(props: {
  email: string;
  /** Seconds before Resend; the attempt it counts for restarts it. */
  resendIn: number;
  attempt: string;
  submitLabel: string;
  /** Why the code can't be sent yet (the terms aren't accepted), said when the button is pressed. */
  notReady?: string;
  onSubmit: (code: string) => Promise<void>;
  onResend: () => Promise<void>;
  /** True while Resend waits for a new human check; entering the code doesn't wait. */
  checking?: boolean;
  onChangeEmail: () => void;
  children?: ReactNode;
}) {
  const [code, setCode] = useState("");
  const [problem, setProblem] = useState<string>();
  const left = useCountdown(props.resendIn, props.attempt);
  const submit = useAction(async () => props.onSubmit(code));
  const resend = useAction(async () => {
    await props.onResend();
    setCode("");
  });
  const send = (e: FormEvent) => {
    e.preventDefault();
    const why = code.length !== CODE_LENGTH ? `Enter the ${CODE_LENGTH}-digit code from the email.` : props.notReady;
    setProblem(why);
    if (!why) void submit.run();
  };
  return (
    <form className="form" onSubmit={send} noValidate>
      <p className="sent" role="status">
        {codeSentTo(props.email)}
      </p>
      <TextField
        id="email-code"
        label="Code"
        inputClass="code"
        autoComplete="one-time-code"
        inputMode="numeric"
        pattern="[0-9]*"
        placeholder="123456"
        value={code}
        error={problem}
        hint="It works once, for 10 minutes. No email? Check the address and your spam folder."
        onChange={(e) => setCode(codeDigits(e.target.value))}
        // eslint-disable-next-line jsx-a11y/no-autofocus -- the code is the only thing to type here
        autoFocus
      />
      {props.children}
      <ErrorText error={submit.error ?? resend.error} />
      <Button variant="pri" block type="submit" busy={submit.busy}>
        {props.submitLabel}
      </Button>
      <div className="links">
        {left > 0 ? (
          <span className="msg">{resendLabel(left)}</span>
        ) : (
          <Button variant="link" busy={resend.busy} onClick={() => void resend.run()}>
            {props.checking ? "Checking…" : resendLabel(left)}
          </Button>
        )}
        <Button variant="link" onClick={props.onChangeEmail}>
          Use a different email
        </Button>
      </div>
    </form>
  );
}
