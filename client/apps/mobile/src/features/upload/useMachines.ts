import { useEffect, useState } from "react";
import { retryDelay } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { Machine } from "@cadenza/app-transport/api";

/** "Agents on <CLI>": every CLI paired with the source, asked for each time the sheet opens and again until it answers. */
export function useMachines(client: Client | undefined, open: boolean) {
  const [machines, setMachines] = useState<Machine[]>([]);
  const [noMachines, setNoMachines] = useState(false);
  useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    setMachines([]);
    setNoMachines(false);
    const load = (attempt: number) =>
      client?.call("machines").then(
        (m) => {
          if (!live) return;
          setMachines(m?.machines ?? []);
          setNoMachines(false);
        },
        () => {
          if (!live) return;
          setNoMachines(true);
          timer = setTimeout(() => void load(attempt + 1), retryDelay(attempt));
        },
      );
    if (open) void load(0);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [client, open]);
  return { machines, noMachines };
}
