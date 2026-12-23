import { useCallback, useEffect, useRef, useState } from "react";
import { DraftConflict, DraftHold, type DraftChoice, type DraftText } from "@cadenza/app-state";
import { errorText, useApp } from "../../context";

const EMPTY: DraftText = { title: "", body: "", files: [] };

/**
 * How long typing pauses before the draft saves.
 * @internal Exported for its tests.
 */
export const SAVE_AFTER_MS = 800;

/** Loads the start once per canvas, and hands it (or the error) over while the editor is open. */
function useStartContent(
  hold: DraftHold,
  draftId: string | undefined,
  onLoad: (got: { text: DraftText; version?: number }) => void,
  onError: (text: string) => void,
) {
  useEffect(() => {
    let live = true;
    hold.open(draftId).then(
      (got) => live && onLoad(got),
      (e: unknown) => live && onError(errorText(e)),
    );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- onLoad and onError write refs and setters: load again only for another canvas
  }, [hold, draftId]);
}

/** The text on the screen, and saving it after each pause, one save at a time. */
function useSaving(hold: DraftHold) {
  const [content, setContent] = useState<DraftText>(EMPTY);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState(false);
  const latest = useRef(content);
  /** Typed since the last save that arrived. */
  const dirty = useRef(false);
  /** Until the draft is here, typing would be saved over it. */
  const loaded = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const chain = useRef<Promise<unknown>>(Promise.resolve());

  const failed = useCallback((e: unknown) => {
    const both = e instanceof DraftConflict;
    setConflict(both);
    setError(both ? "" : errorText(e));
  }, []);

  const succeeded = useCallback((isSaved: boolean) => {
    setSaved(isSaved);
    setConflict(false);
    setError("");
  }, []);

  /** Puts a text on the screen that needs no saving. */
  const show = useCallback(
    (text: DraftText, isSaved: boolean) => {
      loaded.current = true;
      dirty.current = false;
      latest.current = text;
      setContent(text);
      succeeded(isSaved);
    },
    [succeeded],
  );

  const save = useCallback((): Promise<void> => {
    clearTimeout(timer.current);
    const next = chain.current.then(async () => {
      const text = latest.current;
      await hold.save(text);
      if (latest.current === text) dirty.current = false;
      succeeded(true);
    });
    chain.current = next.catch(failed);
    return next;
  }, [hold, failed, succeeded]);

  const change = useCallback(
    (patch: Partial<DraftText>) => {
      if (!loaded.current) return;
      latest.current = { ...latest.current, ...patch };
      dirty.current = true;
      setContent(latest.current);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => void save().catch(() => undefined), SAVE_AFTER_MS);
    },
    [save],
  );

  /** Saves what is not saved yet (Cancel and going back keep the draft). */
  const flush = useCallback(async () => {
    clearTimeout(timer.current);
    if (dirty.current) await save();
  }, [save]);

  /** Drops the save that is due and waits for the one on its way. */
  const settled = useCallback(async () => {
    clearTimeout(timer.current);
    await chain.current;
  }, []);

  return { content, latest, saved, error, setError, conflict, failed, show, save, change, flush, settled };
}

/** A canvas's private draft on the server: saved after each pause, then published or discarded. */
export function useCanvasDraft(start: { artifactId?: string; draftId?: string } = {}) {
  const { client } = useApp();
  const [hold] = useState(() => new DraftHold(client, start.artifactId));
  const [published, setPublished] = useState(0);
  const { content, latest, saved, error, setError, conflict, failed, show, save, change, flush, settled } = useSaving(hold);

  // Where it starts (as on the web): the draft asked for, your draft of this canvas, its published version, or empty.
  useStartContent(
    hold,
    start.draftId,
    (got) => {
      show(got.text, !!hold.id);
      setPublished(got.version ?? 0);
    },
    setError,
  );

  useEffect(() => () => void flush().catch(() => undefined), [flush]);

  /** Saves what is left and publishes it as the canvas's next version; returns the artifact's id. */
  const publish = useCallback(async (): Promise<string> => {
    if (!latest.current.title.trim()) change({ title: "Untitled canvas" });
    await save();
    const out = await client.call("draft-publish", { params: { id: hold.id ?? "" } });
    return out.artifact_id;
  }, [client, change, save, hold, latest]);

  const discard = useCallback(async () => {
    await settled();
    await hold.discard().then(() => show(EMPTY, false), failed);
  }, [hold, settled, show, failed]);

  /** Settles a draft changed in two places. */
  const choose = useCallback(
    async (choice: DraftChoice) => {
      await settled();
      const text = hold.settle(choice, latest.current);
      if (choice !== "theirs") return save();
      show(text, true);
    },
    [hold, latest, save, settled, show],
  );

  const empty = !content.title.trim() && !content.body.trim() && content.files.length === 0;
  return { content, change, publish, flush, discard, choose, saved, error, setError, conflict, empty, published };
}
