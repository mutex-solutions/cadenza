import { useCallback, useEffect, useState } from "react";
import type { Me } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";
import { DataSection } from "./DataSection.tsx";
import { DeleteAccount } from "./DeleteAccount.tsx";

/** The signed-in account, and a way to read it again (after a mode change). */
export function useMe(): { me: Me | null; error: unknown; reload: () => void } {
  const { client } = useServices();
  const [me, setMe] = useState<Me | null>(null);
  const [error, setError] = useState<unknown>(null);
  const begin = useLatest();
  const reload = useCallback(() => {
    const latest = begin();
    setError(null);
    client.call("me").then(
      (m) => latest() && setMe(m),
      (e: unknown) => latest() && setError(e),
    );
  }, [client, begin]);
  useEffect(reload, [reload]);
  return { me, error, reload };
}

/**
 * Settings → Data's export and import, under the retention choice, and
 * Delete account for everyone but the owner; onImported runs after an
 * import, so the page can reload what it replaced, onDeleted after the
 * account is gone. The server's own settings are in /admin (AdminPage).
 */
export function AccountData({ me, onImported, onDeleted }: { me: Me; onImported?: () => void; onDeleted: () => void }) {
  const danger = me.role === "owner" ? undefined : <DeleteAccount me={me} onDeleted={onDeleted} />;
  return <DataSection account={me.owner_id} onImported={onImported} danger={danger} />;
}
