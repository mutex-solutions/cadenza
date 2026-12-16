import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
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

/**
 * Where the editor starts: the draft asked for (a new canvas left as a
 * draft), your draft of this canvas, else the published version, else empty.
 */
async function startingPoint(client: Client, artifactId?: string, draftId?: string): Promise<{ draftId?: string; content: DraftContent }> {
  const load = async (id: string) => {
    const d = await client.call("draft", { params: { id } });
    return { draftId: d.id, content: { title: d.title, body: d.body, files: d.files } };
  };
  if (draftId) return load(draftId);
  if (!artifactId) return { content: { title: "", body: "", files: [] } };
  const { drafts } = await client.call("drafts");
  const mine = drafts.find((d) => d.artifact_id === artifactId);
  if (mine) return load(mine.id);
  const v = await client.call("thread-view", { params: { id: artifactId } });
  const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
  const files = (latest?.attachments ?? []).flatMap((a) => (a.file ? [a.file] : []));
  return { content: { title: v.thread.title, body: latest?.summary ?? "", files } };
}

/** Loads where the editor starts and reports it; a late answer after unmount is dropped. */
function useStartingDraft(
  client: Client,
  artifactId: string | undefined,
  startDraft: string | undefined,
  draftId: MutableRefObject<string | undefined>,
  latest: MutableRefObject<DraftContent>,
  settle: (content: DraftContent, status: DraftStatus, error?: unknown) => void,
): void {
  useEffect(() => {
    let live = true;
    startingPoint(client, artifactId, startDraft).then(
      (s) => {
        if (!live) return;
        draftId.current = s.draftId;
        latest.current = s.content;
        settle(s.content, s.draftId ? "restored" : "clean");
      },
      (e: unknown) => {
        if (!live) return;
        settle(latest.current, "error", e);
      },
    );
    return () => {
      live = false;
    };
  }, [client, artifactId, startDraft, draftId, latest, settle]);
}

/**
 * A canvas draft (R3): loads where to start, saves on its own a moment after
 * each change (drafts are private), and publishes or discards it. Saves run
 * one at a time in order, track the latest saved change, and flush before
 * the editor unmounts so navigating away never drops work.
 */
export function useDraft(artifactId?: string, startDraft?: string) {
  const { client } = useServices();
  const [content, setContent] = useState<DraftContent>({ title: "", body: "", files: [] });
  const [status, setStatus] = useState<DraftStatus>("loading");
  const [error, setError] = useState<unknown>(null);
  const draftId = useRef<string | undefined>(undefined);
  const pending = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const latest = useRef(content);
  const revision = useRef(0);
  const savedRevision = useRef(0);
  const chain = useRef<Promise<void>>(Promise.resolve());
  const alive = useRef(true);

  const settle = useCallback((c: DraftContent, next: DraftStatus, e?: unknown) => {
    if (e !== undefined) setError(e);
    setContent(c);
    setStatus(next);
  }, []);
  useStartingDraft(client, artifactId, startDraft, draftId, latest, settle);

  /** Saves one snapshot at a time, so an older answer never overwrites a newer change. */
  const persist = useCallback(
    (force = false): Promise<void> => {
      const run = async () => {
        if (!force && revision.current <= savedRevision.current) return;
        const rev = revision.current;
        const snapshot = latest.current;
        if (alive.current) setStatus("saving");
        try {
          const out = await client.call("draft-save", { body: { id: draftId.current, artifact_id: artifactId, ...snapshot } });
          draftId.current = out.id;
          if (rev > savedRevision.current) savedRevision.current = rev;
          if (alive.current) {
            setError(null);
            setStatus(revision.current > savedRevision.current ? "saving" : "saved");
          }
        } catch (e) {
          if (alive.current) {
            setError(e);
            setStatus("error");
          }
          throw e;
        }
      };
      const next = chain.current.then(run);
      chain.current = next.catch(() => undefined);
      return next;
    },
    [client, artifactId],
  );

  const change = useCallback(
    (patch: Partial<DraftContent>) => {
      latest.current = { ...latest.current, ...patch };
      revision.current += 1;
      setContent(latest.current);
      clearTimeout(pending.current);
      pending.current = setTimeout(() => {
        pending.current = undefined;
        void persist().catch(() => undefined);
      }, SAVE_AFTER_MS);
    },
    [persist],
  );

  /** Saves a change still waiting for its moment or in flight, e.g. when you leave the editor. */
  const flush = useCallback(async () => {
    clearTimeout(pending.current);
    pending.current = undefined;
    await persist();
  }, [persist]);

  /** Saves what's there (with a title) and publishes it as the next version. */
  const publish = useCallback(async () => {
    if (!latest.current.title.trim()) {
      latest.current = { ...latest.current, title: "Untitled canvas" };
      revision.current += 1;
      if (alive.current) setContent(latest.current);
    }
    clearTimeout(pending.current);
    pending.current = undefined;
    await persist(true);
    // persist() set the id, or threw.
    return client.call("draft-publish", { params: { id: draftId.current ?? "" } });
  }, [client, persist]);

  /** Throws the draft away; the published canvas stays as it is. */
  const discard = useCallback(async () => {
    clearTimeout(pending.current);
    pending.current = undefined;
    await chain.current;
    if (draftId.current) await client.call("draft-discard", { params: { id: draftId.current } });
    draftId.current = undefined;
    savedRevision.current = revision.current;
  }, [client]);

  const flushRef = useRef(flush);
  flushRef.current = flush;
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      void flushRef.current().catch(() => undefined);
    };
  }, []);

  return { content, status, error, change, flush, publish, discard, hasDraft: () => !!draftId.current };
}
