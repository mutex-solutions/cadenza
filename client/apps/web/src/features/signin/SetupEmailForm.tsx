import { useState, type FormEvent } from "react";
import { looksLikeEmail } from "@cadenza/app-state";
import type { Output } from "@cadenza/app-transport";
import { ErrorText, Logo, useAction } from "@cadenza/ui-web";
import { useHumanCheck } from "../../app/humanCheck.tsx";
import { useServices } from "../../app/services.tsx";
import { LegalLinks } from "../hosted/LegalLinks.tsx";
import { CodeEntry } from "./CodeEntry.tsx";
import { PasskeyOffer } from "./PasskeyOffer.tsx";
import { TermsCheck } from "./TermsCheck.tsx";

type Legal = Output<"version">["legal"];

/** A setup code sent: what CodeEntry needs to finish it. */
interface Sent {
  email: string;
  attempt: string;
  resendIn: number;
}

/**
 * First run on a server locked to its owner's address: the owner enters it,
 * then the code from the email (or its link, in this browser) and, when the
 * server has terms, accepts them. The owner is made without a password,
 * signed in, and offered a passkey. Any address gets the same answer.
 */
export function SetupEmailForm({ legal, onDone }: { legal?: Legal; onDone: () => void }) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [bad, setBad] = useState(false);
  const [sent, setSent] = useState<Sent | null>(null);
  const [accepted, setAccepted] = useState(false);
  const [made, setMade] = useState(false);
  const terms = legal?.terms_version;
  const human = useHumanCheck("setup");
  const ask = async (addr: string) => {
    try {
      const out = await client.call("setup-email", { body: { email: addr, turnstile: human.token } });
      setSent({ email: addr, attempt: out.attempt, resendIn: out.resend_in });
    } finally {
      human.reset();
    }
  };
  const send = useAction(ask);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBad(!looksLikeEmail(email));
    if (looksLikeEmail(email)) void send.run(email.trim());
  };
  if (made && sent) return <PasskeyOffer email={sent.email} onDone={onDone} />;
  return (
    <div className="auth card">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>{sent ? "Finish setting up" : "Set up this server"}</h1>
      {sent ? (
        <CodeEntry
          email={sent.email}
          attempt={sent.attempt}
          resendIn={sent.resendIn}
          submitLabel="Finish setup"
          ready={!terms || accepted}
          onSubmit={async (code) => {
            await client.call("setup", {
              body: { attempt: sent.attempt, email_code: code, accept_terms: accepted ? terms : undefined },
            });
            setMade(true);
          }}
          onResend={() => ask(sent.email)}
          onChangeEmail={() => setSent(null)}
        >
          {terms && <TermsCheck legal={legal} checked={accepted} onChange={setAccepted} />}
        </CodeEntry>
      ) : (
        <form onSubmit={submit} noValidate>
          <p className="muted">This is a new Cadenza server. Enter the owner's email address to get a setup code. There is no password.</p>
          <div className="field">
            <label htmlFor="setup-email">Email</label>
            <input
              id="setup-email"
              type="email"
              autoComplete="email"
              placeholder="you@acme.dev"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              // eslint-disable-next-line jsx-a11y/no-autofocus -- the page has one field; setup starts there
              autoFocus
            />
          </div>
          {bad && <p className="error">Enter an email like you@acme.dev</p>}
          <ErrorText error={send.error} />
          <button className="primary wide" type="submit" disabled={send.busy || (human.needed && !human.token)}>
            {send.busy ? "Please wait…" : "Email me a setup code"}
          </button>
        </form>
      )}
      {human.widget}
      {human.error && <p className="error">{human.error}</p>}
      <LegalLinks legal={legal} />
    </div>
  );
}
