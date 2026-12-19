import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { CODE_LENGTH, codeDigits, codeSentTo, resendLabel } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";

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
  /** Whether the button may be pressed with a full code (the terms are accepted). */
  ready?: boolean;
  onSubmit: (code: string) => Promise<void>;
  onResend: () => Promise<void>;
  /** False while a new human check is still running: Resend waits for it, entering the code doesn't. */
  resendReady?: boolean;
  onChangeEmail: () => void;
  children?: ReactNode;
}) {
  const [code, setCode] = useState("");
  const left = useCountdown(props.resendIn, props.attempt);
  const submit = useAction(async () => props.onSubmit(code));
  const resend = useAction(async () => {
    await props.onResend();
    setCode("");
  });
  const full = code.length === CODE_LENGTH;
  const send = (e: FormEvent) => {
    e.preventDefault();
    if (full) void submit.run();
  };
  return (
    <form onSubmit={send} noValidate>
      <p role="status">{codeSentTo(props.email)}</p>
      <div className="field">
        <label htmlFor="email-code">Code</label>
        <input
          id="email-code"
          className="mono"
          autoComplete="one-time-code"
          inputMode="numeric"
          pattern="[0-9]*"
          placeholder="123456"
          value={code}
          onChange={(e) => setCode(codeDigits(e.target.value))}
          // eslint-disable-next-line jsx-a11y/no-autofocus -- the code is the only thing to type here
          autoFocus
        />
        <p className="muted small">It works once, for 10 minutes. No email? Check the address and your spam folder.</p>
      </div>
      {props.children}
      <ErrorText error={submit.error ?? resend.error} />
      <button className="primary wide" type="submit" disabled={submit.busy || !full || props.ready === false}>
        {submit.busy ? "Please wait…" : props.submitLabel}
      </button>
      <div className="row">
        <button
          className="linkbtn small"
          type="button"
          disabled={left > 0 || resend.busy || props.resendReady === false}
          onClick={() => void resend.run()}
        >
          {resendLabel(left)}
        </button>
        <span className="spacer" />
        <button className="linkbtn small" type="button" onClick={props.onChangeEmail}>
          Use a different email
        </button>
      </div>
    </form>
  );
}
