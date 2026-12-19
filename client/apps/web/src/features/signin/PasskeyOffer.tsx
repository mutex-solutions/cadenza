import { useState } from "react";
import { ErrorText, Logo } from "@cadenza/ui-web";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { usePasskeyAdder } from "./usePasskeyAdder.ts";

/**
 * Offered once a passwordless owner is signed in: a passkey is a faster way
 * in than the emailed link. "Not now" goes on; the app keeps asking with its
 * banner until one is added.
 */
export function PasskeyOffer({ email, onDone }: { email?: string; onDone: () => void }) {
  const [codes, setCodes] = useState<string[] | null>(null);
  const add = usePasskeyAdder((c) => {
    if (c?.length) setCodes(c);
    else onDone();
  });
  return (
    <div className="auth card">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>Add a passkey</h1>
      {email && <p>You're set up. You'll sign in with a code emailed to {email}.</p>}
      <p className="muted">Sign in with your face, fingerprint or PIN instead of waiting for an email. Nothing to remember.</p>
      <ErrorText error={add.error} />
      <button className="primary wide" type="button" onClick={() => void add.run()} disabled={add.busy}>
        {add.busy ? "Please wait…" : "Add a passkey"}
      </button>
      <button className="wide" type="button" onClick={onDone} disabled={add.busy}>
        Not now
      </button>
      {codes && <RecoveryCodesDialog codes={codes} onClose={onDone} />}
    </div>
  );
}
