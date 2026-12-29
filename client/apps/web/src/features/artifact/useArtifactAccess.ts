import { useCallback, useEffect, useState } from "react";
import { newestOnly, openRequestsFor, publishedOrNot, type Names } from "@cadenza/app-state";
import type { AccessRequest, ArtifactAccess } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/** Who can read one artifact, the open requests to read it, and the names to show them with. */
export interface AccessData {
  access?: ArtifactAccess;
  level: number;
  requests: AccessRequest[];
  names: Names;
  /** The names are there; until then the rest can already show. */
  named?: boolean;
  error?: unknown;
}

const EMPTY: AccessData = { level: 2, requests: [], names: { machines: [], sessions: [] } };

/** Loads an artifact's access state and reloads it on the server's access.* events. On somebody else's only your own requests and their names are yours to see. */
export function useArtifactAccess(
  id: string,
  mode: "owner" | "requests" | "off" = "owner",
  showNames = true,
): AccessData & { reload: () => Promise<void> } {
  const { client, onChange } = useServices();
  const [data, setData] = useState<AccessData>(EMPTY);
  const [resolved, setResolved] = useState<AccessData>(EMPTY);

  const [ask] = useState(newestOnly);
  const reload = useCallback(async () => {
    const newest = ask();
    if (mode === "off") return;

    try {
      const [access, level, requests] = await Promise.all([
        mode === "owner" ? client.call("artifact-access", { params: { id } }) : undefined,
        mode === "owner" ? client.call("access") : undefined,
        client.call("access-requests"),
      ]);
      if (!newest()) return;
      setData({
        access,
        level: level?.level ?? EMPTY.level,
        requests: openRequestsFor(requests.requests, id),
        names: EMPTY.names,
      });
    } catch (error) {
      if (newest()) setData((d) => ({ ...d, error }));
    }
  }, [client, id, ask, mode]);

  useEffect(() => {
    setData(EMPTY);
    setResolved(EMPTY);
    void reload();
    return onChange((e) => {
      if (!e || e.kind.startsWith("access.") || e.kind === "machine.changed" || publishedOrNot(e, id)) void reload();
    });
  }, [reload, onChange, id]);

  // Most readers see only a rule. Resolve ids for requests, grants and mentions, or when the picker opens.
  const needed = showNames || data.requests.length > 0 || data.access?.rule === "machine" || !!data.access?.grants?.length;
  useEffect(() => {
    // Kept for when names are needed: what shows stays while they are on their way.
    if (!needed) return setResolved(data);
    if (mode === "off" || data === EMPTY || data.error) return;
    let live = true;
    void Promise.all([client.call("machines"), client.call("sessions")]).then(
      ([machines, sessions]) =>
        live && setResolved({ ...data, names: { machines: machines.machines, sessions: sessions.sessions }, named: true }),
      (error: unknown) => live && setResolved((last) => ({ ...last, error })),
    );
    return () => {
      live = false;
    };
  }, [client, data, needed, mode]);
  // Never put a raw machine id on an Allow button while its name is still on the way.
  const shown = mode === "off" ? EMPTY : needed ? resolved : data;
  return { ...shown, error: data.error ?? shown.error, reload };
}
