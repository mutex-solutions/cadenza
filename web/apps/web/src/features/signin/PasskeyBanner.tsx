import { useEffect, useState } from "react";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { usePasskeyAdder } from "./usePasskeyAdder.ts";

/** Asks someone who signs in without a passkey to add one (R48). */
export function PasskeyBanner() {
  const { client } = useServices();
  const [needed, setNeeded] = useState(false);
  const [codes, setCodes] = useState<string[] | null>(null);
  useEffect(() => {
    client.call("me").then(
      (me) => setNeeded(!!me.needs_passkey),
      () => setNeeded(false),
    );
  }, [client]);
  const add = usePasskeyAdder((c) => {
    setNeeded(false);
    if (c?.length) setCodes(c);
  });
  return (
    <>
      {needed && (
        <div className="signin-nudge" role="region" aria-label="Add a passkey">
          <span>Add a passkey: it's the safest way to sign in, and nothing to remember.</span>
          <button className="primary" onClick={() => void add.run()} disabled={add.busy}>
            Add a passkey
          </button>
          <ErrorText error={add.error} />
        </div>
      )}
      {codes && <RecoveryCodesDialog codes={codes} onClose={() => setCodes(null)} />}
    </>
  );
}
