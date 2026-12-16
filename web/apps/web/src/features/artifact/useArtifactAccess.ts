import { useCallback, useEffect, useState } from "react";
import { openRequestsFor, type Names } from "@cadenza/app-state";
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

/**
 * Loads an artifact's access state and reloads it when the server says
 * anything about access changed (the access.* events).
 */
export function useArtifactAccess(id: string): AccessData & { reload: () => Promise<void> } {
  const { client, onChange } = useServices();
  const [data, setData] = useState<AccessData>(EMPTY);

  const reload = useCallback(async () => {
    setData((d) => ({ ...d, error: undefined }));
    try {
      const [access, level, requests, machines, sessions] = await Promise.all([
        client.call("artifact-access", { params: { id } }),
        client.call("access"),
        client.call("access-requests"),
        client.call("machines"),
        client.call("sessions"),
      ]);
      setData({
        access,
        level: level.level,
        requests: openRequestsFor(requests.requests, id),
        names: { machines: machines.machines, sessions: sessions.sessions },
      });
    } catch (error) {
      setData((d) => ({ ...d, error }));
    }
  }, [client, id]);

  useEffect(() => {
    setData(EMPTY);
    void reload();
    return onChange((e) => {
      if (e.kind.startsWith("access.") || e.kind === "machine.changed") void reload();
    });
  }, [reload, onChange]);

  return { ...data, reload };
}
