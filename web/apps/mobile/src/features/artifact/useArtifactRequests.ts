import { useCallback, useEffect, useState } from "react";
import type { AccessRequest, Session } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";

/** Open access requests for one artifact, and the sessions that asked (for their names). */
export function useArtifactRequests(id: string, changed: unknown) {
  const { client } = useApp();
  const [requests, setRequests] = useState<AccessRequest[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const [r, s] = await Promise.all([client.call("access-requests"), client.call("sessions")]);
      setRequests(r.requests.filter((x) => x.artifact_id === id && x.status === "open"));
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

  return { requests, sessionOf: (sid: string) => sessions.find((s) => s.id === sid), reload: load, error };
}
