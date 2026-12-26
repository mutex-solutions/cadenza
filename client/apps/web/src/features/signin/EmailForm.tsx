import { useState, type FormEvent } from "react";
import { looksLikeEmail } from "@cadenza/app-state";
import type { Output } from "@cadenza/app-transport";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { CHECKING, useHumanCheck } from "../../app/humanCheck.tsx";
import { useServices } from "../../app/services.tsx";
import { CodeEntry } from "./CodeEntry.tsx";
import { rememberReturn } from "./returnPath.ts";
import { TermsCheck } from "./TermsCheck.tsx";

/** A code sent: what CodeEntry needs to finish it. */
interface Sent {
  email: string;
  attempt: string;
  resendIn: number;
}

/**
 * "Email me a code": a code for this screen and a link for this browser. The answer never says whether the
 * account exists.
 */
export function EmailForm({
  returnTo,
  legal,
  primary,
  onDone,
}: {
  returnTo?: string;
  legal?: Output<"version">["legal"];
  primary?: boolean;
  onDone: () => void;
}) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [bad, setBad] = useState(false);
  const [sent, setSent] = useState<Sent | null>(null);
  const [accepted, setAccepted] = useState(false);
  // Counts the presses without them, so each one says so again.
  const [needTerms, setNeedTerms] = useState(0);
  const terms = legal?.terms_version;
  const human = useHumanCheck("email");
  const ask = async (addr: string) => {
    const turnstile = await human.ready();
    try {
      const out = await client.call("email-link", {
        body: { email: addr, turnstile, accept_terms: terms && accepted ? terms : undefined },
      });
      rememberReturn(returnTo);
      setSent({ email: addr, attempt: out.attempt, resendIn: out.resend_in });
    } finally {
      human.reset();
    }
  };
  const send = useAction(ask);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBad(!looksLikeEmail(email));
    setNeedTerms((n) => (terms && !accepted ? n + 1 : 0));
    if (looksLikeEmail(email) && (!terms || accepted)) void send.run(email.trim());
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
          checking={human.checking}
          onChangeEmail={() => setSent(null)}
        />
      ) : (
        <form className="form" onSubmit={submit} noValidate>
          <TextField
            id="signin-email"
            label="Email"
            type="email"
            autoComplete="username webauthn"
            placeholder="you@acme.dev"
            value={email}
            error={bad ? "Enter an email like you@acme.dev" : undefined}
            onChange={(e) => setEmail(e.target.value)}
          />
          {terms && <TermsCheck legal={legal} checked={accepted} onChange={setAccepted} />}
          {needTerms > 0 && !accepted && (
            <p key={needTerms} className="error" role="alert">
              Accept the terms to set up this server.
            </p>
          )}
          <ErrorText error={human.formError(send.error)} />
          {human.widget}
          <Button variant={primary ? "pri" : "sec"} block type="submit" busy={send.busy}>
            {human.checking ? CHECKING : "Email me a sign-in code"}
          </Button>
        </form>
      )}
    </>
  );
}
