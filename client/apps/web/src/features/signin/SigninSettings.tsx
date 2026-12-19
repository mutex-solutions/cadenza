import { useEffect, useState } from "react";
import type { Me } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { AccountEmailPanel } from "./AccountEmailPanel.tsx";
import { DevicesPanel } from "./DevicesPanel.tsx";
import { PasskeysPanel } from "./PasskeysPanel.tsx";

/**
 * Everything about your own sign-in on the Settings page: your passkeys and
 * devices, and a pending email address waiting for verification. Passkeys
 * show only when they are a way in on this server (passkeys). The server's
 * sign-in methods and company SSO are in /admin.
 */
export function SigninSettings({ passkeys = true }: { passkeys?: boolean }) {
  const { client } = useServices();
  const [me, setMe] = useState<Me | null>(null);
  useEffect(() => {
    client.call("me").then(setMe, () => setMe(null));
  }, [client]);
  return (
    <>
      <AccountEmailPanel me={me} />
      {passkeys && <PasskeysPanel />}
      <DevicesPanel />
    </>
  );
}
