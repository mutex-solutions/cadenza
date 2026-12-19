import { useCallback, useEffect, useRef, useState } from "react";
import type { FileRef } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";

/** What the editor holds: the fields a draft has. */
export interface CanvasContent {
  title: string;
  body: string;
  files: FileRef[];
}

/**
 * How long typing pauses before the draft saves.
 * @internal Exported for its tests.
 */
export const SAVE_AFTER_MS = 800;

/**
 * A new canvas's private draft on the server (the mock's draft line):
 * each change saves after a pause with draft-save, Publish saves what is
 * left and publishes, Discard throws the draft away.
 */
export function useCanvasDraft() {
  const { client } = useApp();
  const [content, setContent] = useState<CanvasContent>({ title: "", body: "", files: [] });
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState("");
  const latest = useRef(content);
  const draftId = useRef<string | undefined>(undefined);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const chain = useRef<Promise<unknown>>(Promise.resolve());

  const save = useCallback((): Promise<void> => {
    clearTimeout(timer.current);
    timer.current = undefined;
    const next = chain.current.then(async () => {
      const out = await client.call("draft-save", { body: { id: draftId.current, ...latest.current } });
      draftId.current = out.id;
      setSaved(true);
      setError("");
    });
    chain.current = next.catch((e: unknown) => setError(errorText(e)));
    return next;
  }, [client]);

  const change = useCallback(
    (patch: Partial<CanvasContent>) => {
      latest.current = { ...latest.current, ...patch };
      setContent(latest.current);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => void save().catch(() => undefined), SAVE_AFTER_MS);
    },
    [save],
  );

  useEffect(() => () => clearTimeout(timer.current), []);

  /** Saves what is left and publishes it as the canvas's first version; returns the new artifact's id. */
  const publish = useCallback(async (): Promise<string> => {
    if (!latest.current.title.trim()) change({ title: "Untitled canvas" });
    await save();
    const out = await client.call("draft-publish", { params: { id: draftId.current ?? "" } });
    return out.artifact_id;
  }, [client, change, save]);

  /** Saves a pending change now (Cancel keeps the draft). */
  const flush = useCallback(async () => {
    if (timer.current) await save();
  }, [save]);

  const discard = useCallback(async () => {
    clearTimeout(timer.current);
    await chain.current;
    if (draftId.current) await client.call("draft-discard", { params: { id: draftId.current } });
    draftId.current = undefined;
    latest.current = { title: "", body: "", files: [] };
    setContent(latest.current);
    setSaved(false);
  }, [client]);

  const empty = !content.title.trim() && !content.body.trim() && content.files.length === 0;
  return { content, change, publish, flush, discard, saved, error, setError, empty };
}
