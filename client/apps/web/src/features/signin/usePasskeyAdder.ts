import { useAction } from "@cadenza/ui-web";
import { passkeyUsedPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { createPasskey } from "./webauthn.ts";

/** Adds a passkey to the signed-in account; onAdded gets the recovery codes the first one brings. */
export function usePasskeyAdder(onAdded: (codes: string[] | undefined) => void) {
  const { client } = useServices();
  return useAction(async () => {
    const start = await client.call("passkey-add-start", { body: {} });
    const response = await createPasskey(start.options);
    const out = await client.call("passkey-add-finish", { body: { ceremony_id: start.ceremony_id, response } });
    passkeyUsedPref.set(true);
    onAdded(out.recovery_codes);
  });
}
