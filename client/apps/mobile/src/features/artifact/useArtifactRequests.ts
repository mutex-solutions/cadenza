import { useCallback, useEffect, useState } from "react";
import { newestOnly } from "@cadenza/app-state";
import type { AccessRequest, PublishRequest, Session } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";

/** Open access and publish requests for one artifact, and the sessions that asked. */
export function useArtifactRequests(id: string, version: string | number | null | undefined, agentAsked = false) {
  const { client, sync } = useApp();
  const [requests, setRequests] = useState<AccessRequest[]>([]);
  const [publishes, setPublishes] = useState<PublishRequest[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [error, setError] = useState("");

  const [ask] = useState(newestOnly);
  const load = useCallback(async () => {
    const newest = ask();
    try {
      const [r, p] = await Promise.all([
        client.call("access-requests"),
        // An older server, or a member without share hosts, has no publish requests.
        client.call("publish-requests").catch(() => ({ requests: [] as PublishRequest[] })),
      ]);
      if (!newest()) return;
      setRequests(r.requests.filter((x) => x.artifact_id === id && x.status === "open"));
      // One an interrupted allow left under way is listed too: Allow tries it again.
      setPublishes((p?.requests ?? []).filter((x) => x.artifact_id === id));
      setError("");
    } catch (err) {
      if (newest()) setError(errorText(err));
    }
  }, [client, id, ask]);

  // The latest version matters to a publish decision. A read mark or reply changes neither list.
  useEffect(() => {
    if (version === undefined) return;
    void load();
    return sync.onChange((e) => {
      if (e?.thread && e.thread !== id) return;
      if (!e || e.kind.startsWith("access.") || e.kind.startsWith("publish.") || e.kind === "machine.changed") void load();
    });
  }, [sync, load, version, id]);

  useEffect(() => {
    if (!requests.length && !publishes.length && !agentAsked) return;
    let live = true;
    client.call("sessions").then(
      (s) => live && setSessions(s.sessions),
      (err: unknown) => live && setError(errorText(err)),
    );
    return () => {
      live = false;
    };
  }, [client, requests, publishes, agentAsked]);

  return { requests, publishes, sessionOf: (sid: string) => sessions.find((s) => s.id === sid), reload: load, error };
}
