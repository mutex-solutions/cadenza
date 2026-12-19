import { useState, type FormEvent } from "react";
import type { Output } from "@cadenza/app-transport";
import { ErrorText, Logo, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { LegalLinks } from "../hosted/LegalLinks.tsx";
import { PasskeyOffer } from "./PasskeyOffer.tsx";
import { TermsCheck } from "./TermsCheck.tsx";

type Legal = Output<"version">["legal"];

/**
 * The emailed setup link's page on a server locked to its owner's address:
 * the link proved the address, so the owner is made without a password. It
 * asks only for what is left (the terms, when the server has them), then
 * offers a passkey.
 */
export function FinishSetup({
  emailToken,
  email,
  legal,
  onDone,
}: {
  emailToken: string;
  email?: string;
  legal?: Legal;
  onDone: () => void;
}) {
  const { client } = useServices();
  const [accepted, setAccepted] = useState(false);
  const [made, setMade] = useState(false);
  const terms = legal?.terms_version;
  const finish = useAction(async () => {
    await client.call("setup", { body: { email_token: emailToken, accept_terms: accepted ? terms : undefined } });
    setMade(true);
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void finish.run();
  };
  if (made) return <PasskeyOffer onDone={onDone} />;
  return (
    <div className="auth card">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>Finish setting up</h1>
      <p className="muted">
        Your email is confirmed. You'll sign in with a code emailed to {email || "your email address"}: add a passkey for a faster sign-in.
      </p>
      <form onSubmit={submit}>
        {terms && <TermsCheck legal={legal} checked={accepted} onChange={setAccepted} />}
        <ErrorText error={finish.error} />
        <button className="primary wide" type="submit" disabled={finish.busy || (!!terms && !accepted)}>
          {finish.busy ? "Please wait…" : "Finish setup"}
        </button>
      </form>
      <LegalLinks legal={legal} />
    </div>
  );
}
