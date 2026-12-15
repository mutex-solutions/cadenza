import { useCallback, useEffect, useRef, useState } from "react";
import type { Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { useServices } from "../../../app/services.tsx";

/** What the editor holds: the same fields a draft has. */
export interface DraftContent {
  title: string;
  body: string;
  files: FileRef[];
}

export type DraftStatus = "loading" | "clean" | "restored" | "saving" | "saved" | "error";

const SAVE_AFTER_MS = 800;

/** Where the editor starts: your draft of this canvas, else the published version, else empty. */
async function startingPoint(client: Client, artifactId?: string): Promise<{ draftId?: string; content: DraftContent }> {
  if (!artifactId) return { content: { title: "", body: "", files: [] } };
  const { drafts } = await client.call("drafts");
  const mine = drafts.find((d) => d.artifact_id === artifactId);
  if (mine) {
    const d = await client.call("draft", { params: { id: mine.id } });
    return { draftId: d.id, content: { title: d.title, body: d.body, files: d.files } };
  }
  const v = await client.call("thread-view", { params: { id: artifactId } });
  const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
  const files = (latest?.attachments ?? []).flatMap((a) => (a.file ? [a.file] : []));
  return { content: { title: v.thread.title, body: latest?.summary ?? "", files } };
}

/**
 * A canvas draft (R3): loads where to start, saves on its own a moment after
 * each change (drafts are private), and publishes or discards it.
 */
export function useDraft(artifactId?: string) {
  const { client } = useServices();
  const [content, setContent] = useState<DraftContent>({ title: "", body: "", files: [] });
  const [status, setStatus] = useState<DraftStatus>("loading");
  const [error, setError] = useState<unknown>(null);
  const draftId = useRef<string | undefined>(undefined);
  const pending = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const latest = useRef(content);

  useEffect(() => {
    let live = true;
    startingPoint(client, artifactId).then(
      (s) => {
        if (!live) return;
        draftId.current = s.draftId;
        latest.current = s.content;
        setContent(s.content);
        setStatus(s.draftId ? "restored" : "clean");
      },
      (e: unknown) => {
        if (!live) return;
        setError(e);
        setStatus("error");
      },
    );
    return () => {
      live = false;
      clearTimeout(pending.current);
    };
  }, [client, artifactId]);

  const save = useCallback(async () => {
    clearTimeout(pending.current);
    const c = latest.current;
    setStatus("saving");
    try {
      const out = await client.call("draft-save", { body: { id: draftId.current, artifact_id: artifactId, ...c } });
      draftId.current = out.id;
      setStatus("saved");
    } catch (e) {
      setError(e);
      setStatus("error");
      throw e;
    }
  }, [client, artifactId]);

  const change = useCallback(
    (patch: Partial<DraftContent>) => {
      latest.current = { ...latest.current, ...patch };
      setContent(latest.current);
      clearTimeout(pending.current);
      pending.current = setTimeout(() => void save().catch(() => undefined), SAVE_AFTER_MS);
    },
    [save],
  );

  /** Saves what's there (with a title) and publishes it as the next version. */
  const publish = useCallback(async () => {
    if (!latest.current.title.trim()) latest.current = { ...latest.current, title: "Untitled canvas" };
    await save();
    // save() set the id, or threw.
    return client.call("draft-publish", { params: { id: draftId.current ?? "" } });
  }, [client, save]);

  /** Throws the draft away; the published canvas stays as it is. */
  const discard = useCallback(async () => {
    clearTimeout(pending.current);
    if (draftId.current) await client.call("draft-discard", { params: { id: draftId.current } });
    draftId.current = undefined;
  }, [client]);

  return { content, status, error, change, publish, discard, hasDraft: () => !!draftId.current };
}
