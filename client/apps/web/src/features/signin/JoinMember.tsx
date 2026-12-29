/** Opening the page never takes a place. Confirm the new account first. */
import { useCallback, useEffect, useState } from "react";
import { readVersion } from "@cadenza/app-state";
import { ApiError, type Output } from "@cadenza/app-transport";
import { AuthPage, Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { CHECKING, useHumanCheck } from "../../app/humanCheck.tsx";
import { useServices } from "../../app/services.tsx";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { TermsCheck } from "./TermsCheck.tsx";

export function JoinMember({ token, onDone }: { token: string; onDone: () => void }) {
  const { client } = useServices();
  const [version, setVersion] = useState<Output<"version">>();
  const [error, setError] = useState<unknown>(null);
  const [codes, setCodes] = useState<string[]>();
  const [name, setName] = useState("");
  const [accepted, setAccepted] = useState(false);
  const human = useHumanCheck("invite");
  const load = useCallback(() => {
    setError(null);
    void readVersion(client)
      .then(async (v) => {
        if (v.features?.includes("invite-link-check")) await client.call("invite-link-check", { body: { token } });
        return v;
      })
      .then(setVersion, setError);
  }, [client, token]);
  useEffect(load, [load]);
  const terms = version?.legal?.terms_version;
  const ready = !!version && !!name.trim() && (!terms || accepted);
  const join = useAction(async () => {
    const turnstile = await human.ready();
    try {
      const noPasskey = !globalThis.PublicKeyCredential?.parseCreationOptionsFromJSON;
      const joined = await client.call("invite-link-join", {
        body: { token, name: name.trim(), turnstile, accept_terms: terms, no_passkey: noPasskey || undefined },
      });
      if (joined.recovery_codes?.length) setCodes(joined.recovery_codes);
      else onDone();
    } finally {
      human.reset();
    }
  });
  const problem = error ?? join.error;
  const closed = problem instanceof ApiError && problem.kind === "not_found";
  if (codes) return <RecoveryCodesDialog codes={codes} onClose={onDone} beforeFirstPasskey />;
  return (
    <AuthPage title="Join this server">
      <p className="auth-lede">You’ll switch to a new member account in this browser. Save your recovery codes on the next screen.</p>
      {!version && !error && <p role="status">Loading…</p>}
      <ErrorText error={closed ? problem : error} onRetry={closed ? undefined : load} />
      {closed && (
        <a className="btn pri block auth-act" href="/signin">
          Back to sign in
        </a>
      )}
      {version && !closed && (
        <form
          className="form"
          onSubmit={(e) => {
            e.preventDefault();
            if (ready) void join.run();
          }}
        >
          <TextField label="Your name" autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} />
          {terms && <TermsCheck legal={version.legal} checked={accepted} onChange={setAccepted} />}
          <ErrorText error={human.formError(join.error)} />
          {human.widget}
          <Button variant="pri" block type="submit" busy={join.busy} disabled={!ready}>
            {human.checking ? CHECKING : "Join as a member"}
          </Button>
        </form>
      )}
    </AuthPage>
  );
}
