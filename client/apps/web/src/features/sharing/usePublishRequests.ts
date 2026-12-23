/** Agents' open publish and send requests, for all artifacts or one, kept current: an agent can ask again with another reason. */
import { useCallback, useEffect, useRef, useState } from "react";
import { serverHas } from "@cadenza/app-state";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

export function usePublishRequests(artifactId?: string) {
  const { client, sync } = useServices();
  const [requests, setRequests] = useState<PublishRequest[]>([]);
  const [error, setError] = useState<unknown>(null);
  const asked = useRef(0);
  const load = useCallback(async () => {
    const mine = ++asked.current;
    try {
      const all = (await client.call("publish-requests")).requests;
      if (mine !== asked.current) return;
      setRequests(artifactId ? all.filter((r) => r.artifact_id === artifactId) : all);
      setError(null);
    } catch (e) {
      if (mine === asked.current) setError(e);
    }
  }, [client, artifactId]);
  useEffect(() => {
    void load();
    return sync.onChange((e) => {
      if (!e || e.kind.startsWith("publish.")) void load();
    });
  }, [load, sync]);
  /**
   * Answers a request. A no comes back with its undo when the server has one; an allowed copy is out already.
   */
  const answer = async (r: PublishRequest, decision: "allow" | "deny"): Promise<(() => Promise<void>) | undefined> => {
    await client.call("publish-request-decide", { params: { id: r.id }, body: { decision } });
    setRequests((all) => all.filter((x) => x.id !== r.id));
    void load();
    if (decision === "allow" || !(await serverHas(client, "undo-deny"))) return undefined;
    return async () => {
      await client.call("publish-request-undo", { params: { id: r.id } });
      void load();
    };
  };
  return { requests, error, load, answer };
}
