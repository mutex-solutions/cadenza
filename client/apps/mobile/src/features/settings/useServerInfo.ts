import { useEffect, useState } from "react";
import { askVersion, capabilitiesOf, visibleSettings, type Capabilities, type VisibleSettings } from "@cadenza/app-state";
import { useApp } from "../../context";

/** What Settings knows about one source's server: its capabilities, your role, and so which sections show. */
export interface ServerInfo {
  caps: Capabilities;
  version: string;
  role: string | undefined;
  visible: VisibleSettings;
}

/** useServerInfo asks the source in scope its capabilities and your role; null until this one answers, or when that fails. */
export function useServerInfo(): ServerInfo | null {
  const { client } = useApp();
  const [said, setSaid] = useState<{ client: object; info: ServerInfo }>();
  useEffect(() => {
    let live = true;
    if (!client) return;
    void Promise.all([askVersion(client), client.call("me").catch(() => null)]).then(
      ([v, me]) => {
        if (!live) return;
        const caps = capabilitiesOf(v);
        const role = me?.role;
        const info = { caps, version: v?.server ?? "", role, visible: visibleSettings(caps, role) };
        setSaid({ client, info });
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);
  return said && said.client === client ? said.info : null;
}
