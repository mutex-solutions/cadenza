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
type Client = ReturnType<typeof useApp>["client"];

/** What a canvas editor starts from. */
interface Start {
  id?: string;
  c: CanvasContent;
  version?: number;
}

/** The draft asked for, your draft of the canvas, its published version, or null for a new canvas. */
async function loadStart(client: Client, artifactId: string | undefined, draftId: string | undefined): Promise<Start | null> {
  const fromDraft = async (id: string) => {
    const d = await client.call("draft", { params: { id } });
    return { id: d.id, c: { title: d.title, body: d.body, files: d.files } };
  };
  if (draftId) return fromDraft(draftId);
  if (!artifactId) return null;
  const { drafts } = await client.call("drafts");
  const mine = drafts.find((d) => d.artifact_id === artifactId);
  if (mine) return fromDraft(mine.id);
  const v = await client.call("thread-view", { params: { id: artifactId } });
  const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
  const files = (latest?.attachments ?? []).flatMap((a) => (a.file ? [a.file] : []));
  return { c: { title: v.thread.title, body: latest?.summary ?? "", files }, version: v.posts.length };
}

/** Loads the start once per canvas, and hands it (or the error) over while the editor is open. */
function useStartContent(
  client: Client,
  artifactId: string | undefined,
  draftId: string | undefined,
  onLoad: (got: Start) => void,
  onError: (text: string) => void,
) {
  useEffect(() => {
    let live = true;
    loadStart(client, artifactId, draftId).then(
      (got) => live && got && onLoad(got),
      (e: unknown) => live && onError(errorText(e)),
    );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- onLoad and onError write refs and setters: load again only for another canvas
  }, [client, artifactId, draftId]);
}

export function useCanvasDraft(start: { artifactId?: string; draftId?: string } = {}) {
  const { client } = useApp();
  const [content, setContent] = useState<CanvasContent>({ title: "", body: "", files: [] });
  const [saved, setSaved] = useState(false);
  const [published, setPublished] = useState(0);
  const [error, setError] = useState("");
  const latest = useRef(content);
  const draftId = useRef<string | undefined>(undefined);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const artifactId = start.artifactId;

  // Where it starts (as on the web): the draft asked for, your draft of this canvas, its published version, or empty.
  useStartContent(
    client,
    artifactId,
    start.draftId,
    (got) => {
      draftId.current = got.id;
      latest.current = got.c;
      setContent(got.c);
      setSaved(!!got.id);
      setPublished(got.version ?? 0);
    },
    setError,
  );

  const save = useCallback((): Promise<void> => {
    clearTimeout(timer.current);
    timer.current = undefined;
    const next = chain.current.then(async () => {
      const out = await client.call("draft-save", { body: { id: draftId.current, artifact_id: artifactId, ...latest.current } });
      draftId.current = out.id;
      setSaved(true);
      setError("");
    });
    chain.current = next.catch((e: unknown) => setError(errorText(e)));
    return next;
  }, [client, artifactId]);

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
  return { content, change, publish, flush, discard, saved, error, setError, empty, published };
}
