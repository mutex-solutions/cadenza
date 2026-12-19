import { useState } from "react";
import { AuthPage, Button, ErrorText, Icon } from "@cadenza/ui-web";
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
    <AuthPage title="Add a passkey">
      {email && <p className="auth-lede">You're set up. You'll sign in with a code emailed to {email}.</p>}
      <p className="auth-lede">Sign in with your face, fingerprint or PIN instead of waiting for an email. Nothing to remember.</p>
      <ErrorText error={add.error} />
      <Button variant="pri" block icon={<Icon name="passkey" size={18} />} busy={add.busy} onClick={() => void add.run()}>
        Add a passkey
      </Button>
      <Button block onClick={onDone} disabled={add.busy}>
        Not now
      </Button>
      {codes && <RecoveryCodesDialog codes={codes} onClose={onDone} />}
    </AuthPage>
  );
}
