import { useEffect, useState } from "react";
import { isAdmin } from "@cadenza/app-state";
import type { Me } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { AccountEmailPanel } from "./AccountEmailPanel.tsx";
import { DevicesPanel } from "./DevicesPanel.tsx";
import { PasskeysPanel } from "./PasskeysPanel.tsx";
import { SigninMethodsPanel } from "./SigninMethodsPanel.tsx";

/**
 * Everything about signing in on the Settings page. The server's sign-in
 * methods and company SSO are for admins; everyone has their own passkeys
 * and devices, and sees a pending email address waiting for verification.
 */
export function SigninSettings() {
  const { client } = useServices();
  const [me, setMe] = useState<Me | null>(null);
  useEffect(() => {
    client.call("me").then(setMe, () => setMe(null));
  }, [client]);
  const admin = isAdmin(me);
  return (
    <>
      {admin && <SigninMethodsPanel />}
      <AccountEmailPanel me={me} />
      <PasskeysPanel />
      <DevicesPanel />
    </>
  );
}
