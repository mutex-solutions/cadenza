import { useState, type FormEvent } from "react";
import type { Output } from "@cadenza/app-transport";
import { useServices } from "../app/services.tsx";
import { ErrorText } from "../components/ErrorText.tsx";
import { Logo } from "../components/Icon.tsx";
import { LegalLinks } from "../features/hosted/LegalLinks.tsx";
import { useAction } from "../lib/useAsync.ts";

type Legal = Output<"version">["legal"];

/** First run (set the owner password) or log in. */
export function Login({ setup, legal, onDone }: { setup: boolean; legal?: Legal; onDone: () => void }) {
  const { client } = useServices();
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  const [mismatch, setMismatch] = useState(false);
  const [accepted, setAccepted] = useState(false);
  const terms = setup ? legal?.terms_version : undefined;
  const action = useAction(async () => {
    if (setup) await client.call("setup", { body: { password, accept_terms: accepted ? terms : undefined } });
    else await client.call("login", { body: { password } });
    onDone();
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (setup && password !== again) {
      setMismatch(true);
      return;
    }
    setMismatch(false);
    void action.run();
  };

  return (
    <div className="auth card">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>{setup ? "Set your password" : "Log in"}</h1>
      <p className="muted">
        {setup
          ? "This is a new Cadenza server. Choose the password you'll use to log in. Only you can see what your agents show."
          : "Enter your Cadenza password."}
      </p>
      <form onSubmit={submit}>
        <div className="field">
          <label htmlFor="pw">Password</label>
          <input
            id="pw"
            type="password"
            autoComplete={setup ? "new-password" : "current-password"}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
            // eslint-disable-next-line jsx-a11y/no-autofocus -- the page has one field; sign-in starts there
            autoFocus
          />
        </div>
        {setup && (
          <div className="field">
            <label htmlFor="pw2">Type it again</label>
            <input id="pw2" type="password" autoComplete="new-password" value={again} onChange={(e) => setAgain(e.target.value)} required />
          </div>
        )}
        {terms && (
          <div className="field check">
            <input id="terms" type="checkbox" checked={accepted} onChange={(e) => setAccepted(e.target.checked)} required />
            <label htmlFor="terms">
              I accept the{" "}
              <a href={legal?.terms_url} target="_blank" rel="noreferrer">
                terms of service
              </a>
              {legal?.privacy_url && (
                <>
                  {" "}
                  and have read the{" "}
                  <a href={legal.privacy_url} target="_blank" rel="noreferrer">
                    privacy policy
                  </a>
                </>
              )}
              .
            </label>
          </div>
        )}
        {mismatch && <p className="error">The two passwords are different.</p>}
        <ErrorText error={action.error} />
        <button className="primary" type="submit" disabled={action.busy || !password} style={{ width: "100%" }}>
          {action.busy ? "Please wait…" : setup ? "Save password" : "Log in"}
        </button>
      </form>
      <LegalLinks legal={legal} />
    </div>
  );
}
