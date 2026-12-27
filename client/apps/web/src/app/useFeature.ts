// Never offer creation on servers that have not advertised it.
import { useState, useEffect } from "react";
import { askServer, heardHas } from "@cadenza/app-state";
import { useOptionalServices } from "./services.tsx";
export function useFeature(feature: Parameters<typeof heardHas>[1], enabled = true) {
  const client = useOptionalServices()?.client;
  const [accepted, setAccepted] = useState<typeof client>();
  useEffect(() => {
    if (!client || !enabled || heardHas(client, feature) !== undefined) return;
    let live = true;
    void askServer(client, feature).then((yes) => {
      if (live && yes) setAccepted(client);
    });
    return () => {
      live = false;
    };
  }, [client, feature, enabled]);
  return !!client && enabled && (accepted === client || heardHas(client, feature) === true);
}
