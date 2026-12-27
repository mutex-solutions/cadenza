/** Agents' open publish and send requests, for all artifacts or one, kept current: an agent can ask again with another reason, or post a newer version. */
import { useCallback, useEffect, useRef, useState } from "react";
import { publishDecision, serverHas, undoneLateLine } from "@cadenza/app-state";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { useLinesShown, useNameLines } from "../names/useNameLines.ts";
import { useSettled } from "./useSettled.ts";

/** `above` counts what is shown over the cards: when one goes, the next request moves up under the pointer. */
export function usePublishRequests(artifactId?: string, above = 0) {
  const { client, sync, toaster } = useServices();
  const [requests, setRequests] = useState<PublishRequest[]>([]);
  const [error, setError] = useState<unknown>(null);
  const lineOf = useNameLines();
  // A line with your @name comes later than its card, and pushes the buttons down.
  const lines = useLinesShown(requests.filter((r) => r.dest !== "host").map((r) => lineOf(r.id)));
  const settled = useSettled(JSON.stringify([above, requests.map((r) => [r.id, r.version]), lines]));
  /** The request a refusal is about. */
  const [refused, setRefused] = useState("");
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
      if (artifactId && e?.thread && e.thread !== artifactId) return;
      if (!e || e.kind.startsWith("publish.") || e.kind === "post.added") void load();
    });
  }, [load, sync, artifactId]);
  /**
   * Answers a request. A no comes back with its undo when the server has one; an allowed copy is out already. An undo
   * so late that the agent may have heard the no says so.
   * A refused answer reads the requests again: the work may have a newer version to decide about.
   * Sending makes your @name live, so it goes under the one the card shows; undefined when that name has to be looked at first.
   */
  const answer = async (r: PublishRequest, decision: "allow" | "deny"): Promise<{ undo?: () => Promise<void> } | undefined> => {
    const pressed = Date.now();
    const send = (as?: { as?: string }) =>
      client.call("publish-request-decide", { params: { id: r.id }, body: publishDecision(r, decision, as) });
    try {
      if (decision === "deny" || r.dest === "host") await send();
      else if (!(await lineOf(r.id).go(send))) return undefined;
    } catch (e) {
      setRefused(r.id);
      void load();
      throw e;
    }
    setRequests((all) => all.filter((x) => x.id !== r.id));
    void load();
    if (decision === "allow" || !(await serverHas(client, "undo-deny"))) return {};
    const undo = async () => {
      await client.call("publish-request-undo", { params: { id: r.id } });
      const late = undoneLateLine(r, pressed);
      if (late) toaster.show(late);
      void load();
    };
    return { undo };
  };
  return { requests, error, load, answer, lineOf, settled, refused: requests.some((r) => r.id === refused) ? refused : "" };
}
