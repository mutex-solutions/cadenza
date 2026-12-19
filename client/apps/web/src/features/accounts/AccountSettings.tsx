import { useCallback, useEffect, useState } from "react";
import type { Me } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { DataSection } from "./DataSection.tsx";

/** The signed-in account, and a way to read it again (after a mode change). */
export function useMe(): { me: Me | null; error: unknown; reload: () => void } {
  const { client } = useServices();
  const [me, setMe] = useState<Me | null>(null);
  const [error, setError] = useState<unknown>(null);
  const reload = useCallback(() => {
    setError(null);
    client.call("me").then(setMe, setError);
  }, [client]);
  useEffect(reload, [reload]);
  return { me, error, reload };
}

/**
 * Settings → Data's export and import, under the retention choice; onImported
 * runs after an import, so the page can reload what it replaced. The
 * server's own settings are in /admin (AdminPage).
 */
export function AccountData({ me, onImported }: { me: Me; onImported?: () => void }) {
  return <DataSection account={me.owner_id} onImported={onImported} />;
}
