import { useState, type FormEvent } from "react";
import { looksLikeEmail } from "@cadenza/app-state";
import type { Output } from "@cadenza/app-transport";
import { ErrorText, Logo, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { LegalLinks } from "../hosted/LegalLinks.tsx";

type Legal = Output<"version">["legal"];

/**
 * First run on a server locked to its owner's address: the owner enters it,
 * and the emailed link opens the rest of setup in this browser.
 */
export function SetupEmailForm({ legal }: { legal?: Legal }) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [bad, setBad] = useState(false);
  const [sentTo, setSentTo] = useState("");
  const send = useAction(async (addr: string) => {
    await client.call("setup-email", { body: { email: addr } });
    setSentTo(addr);
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setBad(!looksLikeEmail(email));
    if (looksLikeEmail(email)) void send.run(email.trim());
  };
  return (
    <div className="auth card">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>Set up this server</h1>
      {sentTo ? (
        <>
          <p role="status">Check your inbox. We sent a setup link to {sentTo}.</p>
          <p className="muted">Open it in this browser within 10 minutes to choose your password and finish setting up. It works once.</p>
          <button className="wide" type="button" onClick={() => setSentTo("")}>
            Use another address
          </button>
        </>
      ) : (
        <form onSubmit={submit} noValidate>
          <p className="muted">This is a new Cadenza server. Enter the owner's email address to get a setup link.</p>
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
          <button className="primary wide" type="submit" disabled={send.busy}>
            {send.busy ? "Please wait…" : "Email me the setup link"}
          </button>
        </form>
      )}
      <LegalLinks legal={legal} />
    </div>
  );
}
