import { useEffect, useState } from "react";
import { capabilitiesOf, visibleSettings } from "@cadenza/app-state";
import type { Version } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { useMe } from "../accounts/AccountSettings.tsx";

/** Which personal Settings sections apply here, from /api/v1/version and your role (the shared visibleSettings rule). */
interface WebSettingsShow {
  signin: boolean;
  passkeys: boolean;
  trustedDevices: boolean;
  notifications: boolean;
  admin: boolean;
}

/** Reads the server's capabilities once; null until known, so no section flashes in and out. */
export function useServerCaps() {
  const { client } = useServices();
  const { me } = useMe();
  const [version, setVersion] = useState<Version | null>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let active = true;
    client.call("version").then(
      (v) => active && setVersion(v),
      () => active && setFailed(true),
    );
    return () => {
      active = false;
    };
  }, [client]);
  if (!version && !failed) return { version, show: null };
  const caps = capabilitiesOf(version);
  // The web app's push is the server's web push; the generated type has { web, apps } there.
  const webPush = (version as { push?: { web?: boolean } } | null)?.push?.web;
  const vis = visibleSettings({ ...caps, push: typeof webPush === "boolean" ? webPush : caps.push }, me?.role);
  const show: WebSettingsShow = {
    signin: vis.signIn,
    passkeys: vis.signIn && (caps.signinMethods?.includes("passkey") ?? true),
    trustedDevices: vis.devices,
    notifications: vis.notifications,
    admin: vis.serverAdmin,
  };
  return { version, show };
}
