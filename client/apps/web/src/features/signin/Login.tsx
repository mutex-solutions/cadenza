import { useState, type FormEvent } from "react";
import { newId } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import type { Output } from "@cadenza/app-transport";
import { AuthPage, Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { Command } from "../../app/Command.tsx";
import { useServices } from "../../app/services.tsx";
import { LegalLinks } from "../hosted/LegalLinks.tsx";
import { TermsCheck } from "./TermsCheck.tsx";

type Legal = Output<"version">["legal"];

interface LoginProps {
  setup: boolean;
  /** Whether the server asks this browser for its setup token: it says so itself, since a server in a container sees no browser as its own computer's. */
  tokenNeeded?: boolean;
  /** A Local server: by default its password works only on its own computer, which is said with the form, before anybody relies on it. */
  local?: boolean;
  legal?: Legal;
  onDone: () => void;
}

/** First run with the setup token (set the owner password), or sign in. */
export function Login({ setup, tokenNeeded = false, local = false, legal, onDone }: LoginProps) {
  const { client } = useServices();
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  const [problem, setProblem] = useState<string>();
  const [accepted, setAccepted] = useState(false);
  const [token, setToken] = useState("");
  const terms = setup ? legal?.terms_version : undefined;
  // The browser may send the request again by itself: with its number it stays one sign-in.
  const [retryId] = useState(newId);
  const action = useAction(async () => {
    if (setup)
      await client.call("setup", {
        body: { password, accept_terms: accepted ? terms : undefined, setup_token: token.trim() || undefined },
      });
    else await client.call("login", { body: { password, retry_id: retryId } });
    onDone();
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const why = !password
      ? setup
        ? "Choose a password."
        : "Enter your password."
      : setup && password !== again
        ? "The two passwords are different."
        : setup && tokenNeeded && !token.trim()
          ? "Enter the setup token."
          : terms && !accepted
            ? "Accept the terms to continue."
            : undefined;
    setProblem(why);
    if (!why) void action.run();
  };

  return (
    <AuthPage title={setup ? "Set your password" : S.signin.title} fine={<LegalLinks legal={legal} />}>
      <p className="auth-lede">
        {setup
          ? "This is a new Cadenza server. Choose the owner's password. Only you can see what your agents show."
          : "Enter your Cadenza password."}
      </p>
      {setup && local && (
        <p className="msg setup-access">
          {tokenNeeded
            ? "For now, your password works only on the server's own computer. With Docker it usually works nowhere, so stay signed in."
            : "For now, your password works only on this computer."}
          <br />
          Approve by code: <span>Settings → Devices</span>
          <br />
          Home network: <span>Settings → Server → Security</span>
        </p>
      )}
      <form className="form" onSubmit={submit} noValidate>
        <TextField
          id="pw"
          label="Password"
          type="password"
          autoComplete={setup ? "new-password" : "current-password"}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          hint={setup ? "At least 10 characters." : undefined}
          // eslint-disable-next-line jsx-a11y/no-autofocus -- the page has one field; sign-in starts there
          autoFocus
        />
        {setup && (
          <TextField
            id="pw2"
            label="Type it again"
            type="password"
            autoComplete="new-password"
            value={again}
            onChange={(e) => setAgain(e.target.value)}
          />
        )}
        {setup && (
          <TextField
            id="setup-token"
            label="Setup token"
            mono
            autoComplete="off"
            spellCheck={false}
            placeholder="cz_setup_…"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            hint={
              tokenNeeded ? (
                <>
                  Needed here. It starts cz_setup_ and is in the server&apos;s log. With Docker:{" "}
                  <Command>docker compose logs cadenza</Command>. Without Docker: <Command>cadenza-server address</Command>.
                </>
              ) : (
                "Not needed here: this page is open on the server's own computer."
              )
            }
          />
        )}
        {terms && <TermsCheck legal={legal} checked={accepted} onChange={setAccepted} />}
        {problem ? (
          <p className="error" role="alert">
            {problem}
          </p>
        ) : (
          <ErrorText error={action.error} />
        )}
        <Button variant="pri" block type="submit" busy={action.busy}>
          {setup ? "Save password" : S.signin.submit}
        </Button>
      </form>
    </AuthPage>
  );
}
