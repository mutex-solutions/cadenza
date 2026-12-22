import { useCallback, useEffect, useState } from "react";
import type { Me } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { AccountEmailPanel } from "./AccountEmailPanel.tsx";
import { PasskeysPanel } from "./PasskeysPanel.tsx";
import { SecurityLog } from "./SecurityLog.tsx";

/**
 * Your own sign-in on the Settings page: email, passkeys and the security log (what is signed in is under Clients).
 * Adding a passkey shows only when passkeys are a way in here; the ones you have stay manageable either way.
 */
export function SigninSettings({ passkeys = true }: { passkeys?: boolean }) {
  const { client } = useServices();
  const [me, setMe] = useState<Me | null>(null);
  const load = useCallback(() => {
    client.call("me").then(setMe, () => setMe(null));
  }, [client]);
  // The emailed link opens in another tab, so look again when this one is back in front.
  useEffect(() => {
    load();
    window.addEventListener("focus", load);
    return () => window.removeEventListener("focus", load);
  }, [load]);
  return (
    <>
      <AccountEmailPanel me={me} onChanged={load} />
      <PasskeysPanel canAdd={passkeys} />
      <SecurityLog />
    </>
  );
}
