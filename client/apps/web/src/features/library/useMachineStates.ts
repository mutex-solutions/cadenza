import { useEffect, useState } from "react";
import { timeAgo } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

/** A machine counts as online when it was seen in the last few minutes. */
const ONLINE_MS = 5 * 60_000;

/** How a machine is doing, for its library heading: "online" or "offline · seen 3 h ago". */
export function machineState(lastSeen: number | undefined, now: number = Date.now()): { online: boolean; text: string } {
  if (!lastSeen) return { online: false, text: "offline" };
  if (now - lastSeen < ONLINE_MS) return { online: true, text: "online" };
  return { online: false, text: `offline · seen ${timeAgo(lastSeen, now)} ago` };
}

/** Each paired machine's last-seen time, by id; empty until it loads or when it can't. */
export function useMachineStates(): Map<string, number> {
  const { client } = useServices();
  const [seen, setSeen] = useState(new Map<string, number>());
  useEffect(() => {
    let live = true;
    client.call("machines").then(
      (r) => live && setSeen(new Map(r.machines.map((m) => [m.id, m.last_seen_at]))),
      () => {},
    );
    return () => {
      live = false;
    };
  }, [client]);
  return seen;
}
