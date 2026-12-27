/** The computers with a paired CLI, read again when one is paired, renamed or removed. */
import { useEffect, useState } from "react";
import type { Machine } from "@cadenza/app-transport/api";
import { useServices } from "./services.tsx";

const NONE: Machine[] = [];

/** Empty until they load, or when they can't be read. */
export function useMachines(shown: boolean): Machine[] {
  const { client, onChange } = useServices();
  const [machines, setMachines] = useState(NONE);
  useEffect(() => {
    if (!shown) return;
    let newest = 0;
    const read = () => {
      const mine = ++newest;
      client.call("machines").then(
        (r) => mine === newest && setMachines(r.machines),
        () => {},
      );
    };
    read();
    // Without an event the connection is back: one can have been paired meanwhile.
    const stop = onChange((e) => (!e || e.kind === "machine.changed") && read());
    return () => {
      newest = -1;
      stop();
    };
  }, [client, onChange, shown]);
  return machines;
}
