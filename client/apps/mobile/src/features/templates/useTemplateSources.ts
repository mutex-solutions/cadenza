// Only ask when Add opens. Keep the answers through the choice of place and template.
import { useEffect, useState } from "react";
import { whenServerSays } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { Sources } from "../../app/useSources";
import { placesOf } from "../../lib/newPlace";

export function useTemplateSources({ list, conns }: Sources, open: boolean) {
  const [ready, setReady] = useState<Client[]>([]);
  useEffect(() => {
    if (!open) return;
    setReady([]);
    const stops = placesOf({ list, conns }).map(({ id }) => {
      const client = conns[id]?.client;
      if (client)
        return whenServerSays(client, "templates", (yes) => {
          if (yes) setReady((all) => [...all, client]);
        });
      return undefined;
    });
    return () => stops.forEach((stop) => stop?.());
  }, [open, list, conns]);
  return placesOf({ list, conns }).filter(({ id }) => ready.some((client) => client === conns[id]?.client));
}
