import { useEffect, useState } from "react";
import { ErrorText } from "@cadenza/ui-web";
import { makePref, passkeyUsedPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { usePasskeyAdder } from "./usePasskeyAdder.ts";

/** The account that answered "Not now" on this browser. */
const laterPref = makePref<string>("cadenza.passkey-later", "", () => true);

/** Passkeys need a secure page and a browser that has them. */
function canAddPasskey(): boolean {
  return window.isSecureContext !== false && typeof PublicKeyCredential !== "undefined";
}

/** Asks someone who signed in without a passkey to add one, until they add it or answer Not now. */
export function PasskeyBanner() {
  const { client } = useServices();
  // The account to ask, or "".
  const [asking, setAsking] = useState("");
  const later = laterPref.use();
  const [codes, setCodes] = useState<string[] | null>(null);
  useEffect(() => {
    const ask = () => {
      client.call("me").then(
        (me) => setAsking(me.needs_passkey ? me.owner_id : ""),
        () => setAsking(""),
      );
    };
    ask();
    // Settings can add one too: the server is asked again then.
    return passkeyUsedPref.subscribe(ask);
  }, [client]);
  const add = usePasskeyAdder((c) => {
    setAsking("");
    if (c?.length) setCodes(c);
  });
  return (
    <>
      {asking && asking !== later && canAddPasskey() && (
        <div className="signin-nudge" role="region" aria-label="Add a passkey">
          <span>Add a passkey: it's the safest way to sign in, and nothing to remember.</span>
          <button className="btn pri sm" onClick={() => void add.run()} disabled={add.busy}>
            Add a passkey
          </button>
          <button className="btn sm" onClick={() => laterPref.set(asking)} disabled={add.busy}>
            Not now
          </button>
          <ErrorText error={add.error} />
        </div>
      )}
      {codes && <RecoveryCodesDialog codes={codes} onClose={() => setCodes(null)} />}
    </>
  );
}
