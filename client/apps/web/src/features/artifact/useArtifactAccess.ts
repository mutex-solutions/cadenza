import { useCallback, useEffect, useState } from "react";
import { newestOnly, openRequestsFor, type Names } from "@cadenza/app-state";
import type { AccessRequest, ArtifactAccess } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/** Who can read one artifact, the open requests to read it, and the names to show them with. */
export interface AccessData {
  access?: ArtifactAccess;
  level: number;
  requests: AccessRequest[];
  names: Names;
  error?: unknown;
}

const EMPTY: AccessData = { level: 2, requests: [], names: { machines: [], sessions: [] } };

/** Loads an artifact's access state and reloads it on the server's access.* events. */
export function useArtifactAccess(id: string): AccessData & { reload: () => Promise<void> } {
  const { client, onChange } = useServices();
  const [data, setData] = useState<AccessData>(EMPTY);

  const [ask] = useState(newestOnly);
  const reload = useCallback(async () => {
    const newest = ask();
    setData((d) => ({ ...d, error: undefined }));
    try {
      const [access, level, requests, machines, sessions] = await Promise.all([
        client.call("artifact-access", { params: { id } }),
        client.call("access"),
        client.call("access-requests"),
        client.call("machines"),
        client.call("sessions"),
      ]);
      if (!newest()) return;
      setData({
        access,
        level: level.level,
        requests: openRequestsFor(requests.requests, id),
        names: { machines: machines.machines, sessions: sessions.sessions },
      });
    } catch (error) {
      if (newest()) setData((d) => ({ ...d, error }));
    }
  }, [client, id, ask]);

  useEffect(() => {
    setData(EMPTY);
    void reload();
    return onChange((e) => {
      if (!e || e.kind.startsWith("access.") || e.kind === "machine.changed") void reload();
    });
  }, [reload, onChange]);

  return { ...data, reload };
}
