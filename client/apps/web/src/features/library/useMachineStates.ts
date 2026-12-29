import { serverNow } from "@cadenza/app-transport";
import { useMemo } from "react";
import { agoText } from "@cadenza/app-state";
import { useMachines } from "../../app/useMachines.ts";

const ONLINE_MS = 5 * 60_000;

/** How a machine is doing, for its library heading: "online" or "offline · seen 3 h ago". */
export function machineState(lastSeen: number | undefined, now: number = serverNow()): { online: boolean; text: string } {
  if (!lastSeen) return { online: false, text: "offline" };
  if (now - lastSeen < ONLINE_MS) return { online: true, text: "online" };
  return { online: false, text: `offline · seen ${agoText(lastSeen, now)}` };
}

/** Each paired machine's last-seen time, by id; empty until it loads or when it can't. */
export function useMachineStates(shown: boolean): Map<string, number> {
  const machines = useMachines(shown);
  return useMemo(() => new Map(machines.map((m) => [m.id, m.last_seen_at])), [machines]);
}
