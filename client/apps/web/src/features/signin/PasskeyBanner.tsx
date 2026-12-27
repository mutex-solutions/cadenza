import { useEffect, useState } from "react";
import type { Me } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { makePref, passkeyUsedPref } from "../../app/prefs.ts";
import { usePath } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { CornerNote } from "../../app/shell/CornerNote.tsx";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { usePasskeyAdder } from "./usePasskeyAdder.ts";

/** The account that answered "Not now" on this browser. */
const laterPref = makePref<string>("cadenza.passkey-later", "", () => true);

/** Passkeys need a secure page and a browser that has them. */
function canAddPasskey(): boolean {
  return window.isSecureContext !== false && typeof PublicKeyCredential !== "undefined";
}

/**
 * Asks someone who signed in without a passkey to add one, until they add it or answer Not now. Only on the library:
 * elsewhere it could cover what is being read, written or answered.
 */
export function PasskeyBanner({ initial }: { initial?: Me }) {
  const { client } = useServices();
  // The account to ask, or "".
  const [asking, setAsking] = useState("");
  const [checkCodes, setCheckCodes] = useState("");
  const [remind, setRemind] = useState(false);
  const later = laterPref.use();
  const inLibrary = usePath() === "/";
  const [codes, setCodes] = useState<string[] | null>(null);
  useEffect(() => {
    const show = (me: Me) => {
      setAsking(me.needs_passkey ? me.owner_id : "");
      setCheckCodes(me.mode && me.mode !== "local" ? me.owner_id : "");
    };
    const ask = () => void client.call("me").then(show, () => setAsking(""));
    if (initial) show(initial);
    else ask();
    // Settings can add one too: the server is asked again then.
    return passkeyUsedPref.subscribe(ask);
  }, [client, initial]);
  useEffect(() => {
    if (!inLibrary || !checkCodes) return;
    const seen = makePref<boolean>(`cadenza.recovery-seen.${checkCodes}`, false, () => true);
    if (seen.get()) return;
    let live = true;
    client.call("passkeys").then(
      (list) => {
        if (!live) return;
        setCheckCodes("");
        if (!list.old_recovery_codes) return;
        setRemind(true);
        seen.set(true);
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client, checkCodes, inLibrary]);
  useEffect(() => {
    if (!inLibrary) setRemind(false);
  }, [inLibrary]);
  const add = usePasskeyAdder((c) => {
    setAsking("");
    if (c?.length) setCodes(c);
  });
  return (
    <>
      {inLibrary && !remind && asking && asking !== later && canAddPasskey() && (
        <CornerNote label="Add a passkey" waits>
          <p>Add a passkey: it's the safest way to sign in, and nothing to remember.</p>
          <div className="corner-acts">
            <button className="btn pri sm" onClick={() => void add.run()} disabled={add.busy}>
              Add a passkey
            </button>
            <button className="btn sm" onClick={() => laterPref.set(asking)} disabled={add.busy}>
              Not now
            </button>
          </div>
          <ErrorText error={add.error} />
        </CornerNote>
      )}
      {inLibrary && remind && (
        <CornerNote label="Recovery codes" waits>
          <p>Your shorter recovery codes still work. Make longer ones in Settings → Account.</p>
          <div className="corner-acts">
            <button className="btn sm" onClick={() => setRemind(false)}>
              Dismiss
            </button>
          </div>
        </CornerNote>
      )}
      {codes && <RecoveryCodesDialog codes={codes} onClose={() => setCodes(null)} />}
    </>
  );
}
