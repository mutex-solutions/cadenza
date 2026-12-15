import { useEffect, useState } from "react";
import { isAdmin } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { DevicesPanel } from "./DevicesPanel.tsx";
import { PasskeysPanel } from "./PasskeysPanel.tsx";
import { SigninMethodsPanel } from "./SigninMethodsPanel.tsx";

/**
 * Everything about signing in on the Settings page. The server's sign-in
 * methods and company SSO are for admins; everyone has their own passkeys
 * and devices.
 */
export function SigninSettings() {
  const { client } = useServices();
  const [admin, setAdmin] = useState(false);
  useEffect(() => {
    client.call("me").then(
      (me) => setAdmin(isAdmin(me)),
      () => setAdmin(false),
    );
  }, [client]);
  return (
    <>
      {admin && <SigninMethodsPanel />}
      <PasskeysPanel />
      <DevicesPanel />
    </>
  );
}
