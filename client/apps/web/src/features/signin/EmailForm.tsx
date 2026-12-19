import { useState, type FormEvent } from "react";
import { looksLikeEmail } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useHumanCheck } from "../../app/humanCheck.tsx";
import { useServices } from "../../app/services.tsx";
import { CodeEntry } from "./CodeEntry.tsx";
import { rememberReturn } from "./returnPath.ts";

/** A code sent: what CodeEntry needs to finish it. */
interface Sent {
  email: string;
  attempt: string;
  resendIn: number;
}

/**
 * "Email me a code": the email has a 6-digit code for this screen and a link
 * for this browser. The answer never says whether the account exists.
 */
export function EmailForm({ returnTo, onDone }: { returnTo?: string; onDone: () => void }) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [bad, setBad] = useState(false);
  const [sent, setSent] = useState<Sent | null>(null);
  const human = useHumanCheck("email");
  const ask = async (addr: string) => {
    try {
      const out = await client.call("email-link", { body: { email: addr, turnstile: human.token } });
      rememberReturn(returnTo);
      setSent({ email: addr, attempt: out.attempt, resendIn: out.resend_in });
    } finally {
      human.reset();
    }
  };
  const waiting = human.needed && !human.token;
  const send = useAction(ask);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBad(!looksLikeEmail(email));
    if (looksLikeEmail(email)) void send.run(email.trim());
  };
  return (
    <>
      {sent ? (
        <CodeEntry
          email={sent.email}
          attempt={sent.attempt}
          resendIn={sent.resendIn}
          submitLabel="Sign in"
          onSubmit={async (code) => {
            await client.call("email-code", { body: { attempt: sent.attempt, code } });
            onDone();
          }}
          onResend={() => ask(sent.email)}
          onChangeEmail={() => setSent(null)}
        />
      ) : (
        <form onSubmit={submit} noValidate>
          <div className="field">
            <label htmlFor="signin-email">Email</label>
            <input
              id="signin-email"
              type="email"
              autoComplete="username webauthn"
              placeholder="you@acme.dev"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </div>
          <button className="wide" type="submit" disabled={send.busy || waiting}>
            Email me a sign-in code
          </button>
          {bad && (
            <p className="error" role="status">
              Enter an email like you@acme.dev
            </p>
          )}
          <ErrorText error={send.error} />
        </form>
      )}
      {human.widget}
      {human.error && <p className="error">{human.error}</p>}
    </>
  );
}
