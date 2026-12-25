import { useCallback, useEffect, useState } from "react";
import type { AccessRequest, PublishRequest, Session } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";

/** Open access and publish requests for one artifact, and the sessions that asked. */
export function useArtifactRequests(id: string, changed: unknown) {
  const { client } = useApp();
  const [requests, setRequests] = useState<AccessRequest[]>([]);
  const [publishes, setPublishes] = useState<PublishRequest[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const [r, s, p] = await Promise.all([
        client.call("access-requests"),
        client.call("sessions"),
        // An older server, or a member without share hosts, has no publish requests.
        client.call("publish-requests").catch(() => ({ requests: [] as PublishRequest[] })),
      ]);
      setRequests(r.requests.filter((x) => x.artifact_id === id && x.status === "open"));
      // One an interrupted allow left under way is listed too: Allow tries it again.
      setPublishes((p?.requests ?? []).filter((x) => x.artifact_id === id));
      setSessions(s.sessions);
      setError("");
    } catch (err) {
      setError(errorText(err));
    }
  }, [client, id]);

  // Reload whenever the artifact changes on the server (the change feed refreshes it).
  useEffect(() => {
    void load();
  }, [load, changed]);

  return { requests, publishes, sessionOf: (sid: string) => sessions.find((s) => s.id === sid), reload: load, error };
}
