/** Whether agents may make public links to what they can read on a source; the last answer at once, then the server's. */
import { useEffect, useState } from "react";
import { agentPublishing, agentsPublished, onAgentsPublish } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";

export function useAgentPublishing(client: Client | undefined): boolean {
  const [on, setOn] = useState(() => !!client && agentsPublished(client));
  useEffect(() => {
    setOn(client ? agentsPublished(client) : false);
    if (!client) return;
    let live = true;
    void agentPublishing(client).then((p) => live && setOn(!!p?.on));
    const stop = onAgentsPublish(client, setOn);
    return () => {
      live = false;
      stop();
    };
  }, [client]);
  return on;
}
