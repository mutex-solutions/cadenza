import { useEffect, useState } from "react";
import { askVersion, capabilitiesOf, visibleSettings } from "@cadenza/app-state";
import type { Version } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/** Which personal Settings sections apply here, from /api/v1/version and your role (the shared visibleSettings rule). */
interface WebSettingsShow {
  signin: boolean;
  passkeys: boolean;
  trustedDevices: boolean;
  notifications: boolean;
  admin: boolean;
}

/** Reads the server's capabilities once; null until known, so no section flashes in and out. Another server starts anew. */
export function useServerCaps(role?: string) {
  const { client } = useServices();
  const [said, setSaid] = useState<{ client: object; version: Version | null }>();
  const heard = said?.client === client ? said : undefined;
  const version = heard?.version ?? null;
  useEffect(() => {
    let active = true;
    askVersion(client).then(
      (v) => active && setSaid({ client, version: v }),
      () => active && setSaid({ client, version: null }),
    );
    return () => {
      active = false;
    };
  }, [client]);
  if (!heard) return { version, show: null };
  const caps = capabilitiesOf(version);
  // The web app's push is the server's web push; the generated type has { web, apps } there.
  const webPush = (version as { push?: { web?: boolean } } | null)?.push?.web;
  const vis = visibleSettings({ ...caps, push: typeof webPush === "boolean" ? webPush : caps.push }, role);
  const show: WebSettingsShow = {
    signin: vis.signIn,
    passkeys: vis.signIn && (caps.signinMethods?.includes("passkey") ?? true),
    trustedDevices: vis.devices,
    notifications: vis.notifications,
    admin: vis.serverAdmin,
  };
  return { version, show };
}
