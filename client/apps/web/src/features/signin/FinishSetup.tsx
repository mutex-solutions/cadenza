import { useState, type FormEvent } from "react";
import type { Output } from "@cadenza/app-transport";
import { AuthPage, Button, ErrorText, useAction } from "@cadenza/ui-web";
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
  const [problem, setProblem] = useState<string>();
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const why = terms && !accepted ? "Accept the terms to finish setting up." : undefined;
    setProblem(why);
    if (!why) void finish.run();
  };
  if (made) return <PasskeyOffer onDone={onDone} />;
  return (
    <AuthPage title="Finish setting up" fine={<LegalLinks legal={legal} />}>
      <p className="auth-lede">
        Your email is confirmed. You'll sign in with a code emailed to {email || "your email address"}: add a passkey for a faster sign-in.
      </p>
      <form className="form" onSubmit={submit} noValidate>
        {terms && <TermsCheck legal={legal} checked={accepted} onChange={setAccepted} />}
        {problem && (
          <p className="error" role="alert">
            {problem}
          </p>
        )}
        <ErrorText error={finish.error} />
        <Button variant="pri" block type="submit" busy={finish.busy}>
          Finish setup
        </Button>
      </form>
    </AuthPage>
  );
}
