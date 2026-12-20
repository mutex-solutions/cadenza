import { useEffect, useState } from "react";
import { capabilitiesOf, visibleSettings, type Capabilities, type VisibleSettings } from "@cadenza/app-state";
import { useApp } from "../../context";

/** What Settings knows about one source's server: its capabilities, your role, and so which sections show. */
export interface ServerInfo {
  caps: Capabilities;
  version: string;
  role: string | undefined;
  visible: VisibleSettings;
}

/** useServerInfo asks the source in scope its capabilities and your role; null until it answers, or when that fails. */
export function useServerInfo(): ServerInfo | null {
  const { client } = useApp();
  const [info, setInfo] = useState<ServerInfo | null>(null);
  useEffect(() => {
    let live = true;
    if (!client) return;
    void Promise.all([client.call("version"), client.call("me").catch(() => null)]).then(
      ([v, me]) => {
        if (!live) return;
        const caps = capabilitiesOf(v);
        const role = me?.role;
        setInfo({ caps, version: v?.server ?? "", role, visible: visibleSettings(caps, role) });
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);
  return info;
}
