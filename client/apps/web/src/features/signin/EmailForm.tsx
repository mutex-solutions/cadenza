import { useEffect, useState, type FormEvent } from "react";
import { looksLikeEmail } from "@cadenza/app-state";
import type { Output } from "@cadenza/app-transport";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { CHECKING, useHumanCheck } from "../../app/humanCheck.tsx";
import { SENT_KEY } from "../../app/kept.ts";
import { useServices } from "../../app/services.tsx";
import { CodeEntry } from "./CodeEntry.tsx";
import { rememberReturn } from "./returnPath.ts";
import { TermsCheck } from "./TermsCheck.tsx";

/** A code sent: what CodeEntry needs to finish it. */
interface Sent {
  email: string;
  attempt: string;
  resendIn: number;
  /** When Resend comes and when the code ends, in this browser's time. */
  resendAt: number;
  until: number;
  /** The terms were accepted for it: Resend says so again. */
  accepted: boolean;
}

/** As long as a code works. */
const SENT_TTL = 10 * 60_000;

/** The code this tab waited for when it was reloaded, while it still works. */
function keptSent(): Sent | null {
  try {
    const v = JSON.parse(sessionStorage.getItem(SENT_KEY) ?? "null") as Sent | null;
    const now = Date.now();
    return v && now < v.until ? { ...v, resendIn: Math.max(0, Math.ceil((v.resendAt - now) / 1000)) } : null;
  } catch {
    return null; // storage blocked: nothing is kept
  }
}

/** Keeps it for this tab only; null forgets it. */
function keepSent(sent: Sent | null): void {
  try {
    if (sent) sessionStorage.setItem(SENT_KEY, JSON.stringify(sent));
    else sessionStorage.removeItem(SENT_KEY);
  } catch {
    /* storage blocked: a reload starts again */
  }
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
  const [sent, setSent] = useState(keptSent);
  const [accepted, setAccepted] = useState(sent?.accepted ?? false);
  // Kept while the screen shows: only a reload finds it again.
  useEffect(() => {
    keepSent(sent);
    return () => keepSent(null);
  }, [sent]);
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
      const now = Date.now();
      const times = { resendIn: out.resend_in, resendAt: now + out.resend_in * 1000, until: now + SENT_TTL };
      setSent({ email: addr, attempt: out.attempt, ...times, accepted });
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
            keepSent(null);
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
              Accept the terms to continue.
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
