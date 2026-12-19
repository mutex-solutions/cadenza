import { useState, type FormEvent } from "react";
import { S } from "@cadenza/strings";
import type { Output } from "@cadenza/app-transport";
import { ErrorText, Logo, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { LegalLinks } from "../hosted/LegalLinks.tsx";

type Legal = Output<"version">["legal"];

/**
 * First run (set the owner password) or sign in. On a server locked to its
 * owner's address, emailToken is the setup link's token, sent instead of the
 * setup token.
 */
export function Login({ setup, legal, onDone, emailToken }: { setup: boolean; legal?: Legal; onDone: () => void; emailToken?: string }) {
  const { client } = useServices();
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  const [mismatch, setMismatch] = useState(false);
  const [accepted, setAccepted] = useState(false);
  const [token, setToken] = useState("");
  const terms = setup ? legal?.terms_version : undefined;
  const action = useAction(async () => {
    if (setup)
      await client.call("setup", {
        body: {
          password,
          accept_terms: accepted ? terms : undefined,
          setup_token: emailToken ? undefined : token.trim() || undefined,
          email_token: emailToken,
        },
      });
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
      <h1>{setup ? "Set your password" : S.signin.title}</h1>
      <p className="muted">
        {emailToken
          ? "Your email is confirmed. Choose the password you'll use to sign in, then add a passkey when Cadenza asks."
          : setup
            ? "This is a new Cadenza server. Choose the password you'll use to sign in. Only you can see what your agents show."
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
        {setup && !emailToken && (
          <div className="field">
            <label htmlFor="setup-token">Setup token</label>
            <input id="setup-token" autoComplete="off" spellCheck={false} value={token} onChange={(e) => setToken(e.target.value)} />
            <p className="muted">
              From the server's log, starting cz_setup_. Not needed when you open Cadenza on the server's own computer.
            </p>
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
          {action.busy ? "Please wait…" : setup ? "Save password" : S.signin.submit}
        </button>
      </form>
      <LegalLinks legal={legal} />
    </div>
  );
}
