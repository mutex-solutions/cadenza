import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
import { discardDraft, isGone, saveDraft } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import type { Toaster } from "@cadenza/ui-web";
import { draftsChanged } from "../../../app/drafts.ts";
import { useServices } from "../../../app/services.tsx";

/** What the editor holds: the same fields a draft has. */
export interface DraftContent {
  title: string;
  body: string;
  files: FileRef[];
}

export type DraftStatus = "loading" | "load-error" | "clean" | "restored" | "saving" | "saved" | "error";

const SAVE_AFTER_MS = 800;

interface UnsavedDraft {
  content: DraftContent;
  error: unknown;
}

/** Edits that failed to save on navigation, kept so reopening the editor can retry them. */
const unsavedDrafts = new Map<string, UnsavedDraft>();

/** A canvas's edits are kept under the canvas: its draft may be gone, or be another one, when the editor reopens. */
function draftKey(draftId: string | undefined, artifactId: string | undefined): string {
  return artifactId ? `a:${artifactId}` : draftId ? `d:${draftId}` : "new";
}

/** @internal Exported for its tests. */
export function forgetUnsavedDrafts(): void {
  unsavedDrafts.clear();
}

/** Where the editor starts: the draft asked for, your draft of this canvas, the published version, or empty. */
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

interface LoadContext {
  client: Client;
  artifactId?: string;
  startDraft?: string;
  attempt: number;
  draftId: MutableRefObject<string | undefined>;
  latest: MutableRefObject<DraftContent>;
  revision: MutableRefObject<number>;
  savedRevision: MutableRefObject<number>;
  ready: MutableRefObject<boolean>;
  settle: (content: DraftContent, status: DraftStatus, error?: unknown) => void;
}

/** Loads the starting point, or an unsaved snapshot for retry; a late answer is dropped. */
function useStartingDraft(o: LoadContext): void {
  const { client, artifactId, startDraft, attempt, draftId, latest, revision, savedRevision, ready, settle } = o;
  useEffect(() => {
    let live = true;
    ready.current = false;
    /** Takes up edits that failed to save, if there are any. */
    const recover = (id: string | undefined, key: string): boolean => {
      const saved = unsavedDrafts.get(key);
      if (!saved) return false;
      unsavedDrafts.delete(key);
      draftId.current = id;
      revision.current = 1;
      savedRevision.current = 0;
      latest.current = saved.content;
      ready.current = true;
      settle(saved.content, "error", saved.error);
      return true;
    };
    startingPoint(client, artifactId, startDraft).then(
      (s) => {
        if (!live || recover(s.draftId, draftKey(s.draftId, artifactId))) return;
        draftId.current = s.draftId;
        revision.current = 0;
        savedRevision.current = 0;
        latest.current = s.content;
        ready.current = true;
        settle(s.content, s.draftId ? "restored" : "clean");
      },
      (e: unknown) => {
        if (!live) return;
        // The draft or the canvas is gone, but edits to it are still here.
        if (isGone(e) && recover(undefined, draftKey(startDraft, artifactId))) return;
        ready.current = false;
        settle(latest.current, "load-error", e);
      },
    );
    return () => {
      live = false;
    };
  }, [client, artifactId, startDraft, attempt, draftId, latest, revision, savedRevision, ready, settle]);
}

interface SaveContext {
  client: Client;
  artifactId?: string;
  draftId: MutableRefObject<string | undefined>;
  revision: MutableRefObject<number>;
  savedRevision: MutableRefObject<number>;
  latest: MutableRefObject<DraftContent>;
  alive: MutableRefObject<boolean>;
  setStatus: (s: DraftStatus) => void;
  setError: (e: unknown) => void;
  onSaved: () => void;
}

/** Saves one snapshot; marks only the revision it sent as saved. */
async function saveOnce(ctx: SaveContext, force: boolean): Promise<void> {
  if (!force && ctx.revision.current <= ctx.savedRevision.current) return;
  const rev = ctx.revision.current;
  const snapshot = ctx.latest.current;
  if (ctx.alive.current) ctx.setStatus("saving");
  try {
    ctx.draftId.current = await saveDraft(ctx.client, { draftId: ctx.draftId.current, artifactId: ctx.artifactId }, snapshot);
    if (rev > ctx.savedRevision.current) ctx.savedRevision.current = rev;
    if (ctx.alive.current) {
      ctx.setError(null);
      ctx.setStatus(ctx.revision.current > ctx.savedRevision.current ? "saving" : "saved");
    }
    ctx.onSaved();
  } catch (e) {
    if (ctx.alive.current) {
      ctx.setError(e);
      ctx.setStatus("error");
    }
    throw e;
  }
}

function cancelPending(pending: MutableRefObject<ReturnType<typeof setTimeout> | undefined>): void {
  clearTimeout(pending.current);
  pending.current = undefined;
}

/** Flushes a pending save when the editor unmounts; a failure keeps the snapshot for retry. */
function useFlushOnUnmount(flush: () => Promise<void>, onFail: (e: unknown) => void, alive: MutableRefObject<boolean>): void {
  const ref = useRef({ flush, onFail });
  ref.current = { flush, onFail };
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      void ref.current.flush().catch((e: unknown) => ref.current.onFail(e));
    };
  }, [alive]);
}

interface SaverArgs {
  client: Client;
  artifactId?: string;
  draftId: MutableRefObject<string | undefined>;
  pending: MutableRefObject<ReturnType<typeof setTimeout> | undefined>;
  latest: MutableRefObject<DraftContent>;
  revision: MutableRefObject<number>;
  savedRevision: MutableRefObject<number>;
  ready: MutableRefObject<boolean>;
  alive: MutableRefObject<boolean>;
  setStatus: (s: DraftStatus) => void;
  setError: (e: unknown) => void;
  setContent: (c: DraftContent) => void;
  toaster: Toaster;
}

interface PublishArgs {
  client: Client;
  draftId: MutableRefObject<string | undefined>;
  pending: MutableRefObject<ReturnType<typeof setTimeout> | undefined>;
  latest: MutableRefObject<DraftContent>;
  revision: MutableRefObject<number>;
  alive: MutableRefObject<boolean>;
  setContent: (c: DraftContent) => void;
  persist: (force?: boolean) => Promise<void>;
}

async function publishDraft(a: PublishArgs) {
  if (!a.latest.current.title.trim()) {
    a.latest.current = { ...a.latest.current, title: "Untitled canvas" };
    a.revision.current += 1;
    if (a.alive.current) a.setContent(a.latest.current);
  }
  cancelPending(a.pending);
  await a.persist(true);
  const out = await a.client.call("draft-publish", { params: { id: a.draftId.current ?? "" } });
  draftsChanged();
  return out;
}

/** Throws the draft away. Whether or not the server could, what was typed is not saved again on the way out. */
async function discard(
  client: Client,
  draftId: MutableRefObject<string | undefined>,
  pending: MutableRefObject<ReturnType<typeof setTimeout> | undefined>,
  chain: MutableRefObject<Promise<void>>,
  revision: MutableRefObject<number>,
  savedRevision: MutableRefObject<number>,
): Promise<void> {
  cancelPending(pending);
  await chain.current;
  try {
    if (draftId.current) await discardDraft(client, draftId.current);
  } finally {
    savedRevision.current = revision.current;
  }
  draftId.current = undefined;
  draftsChanged();
}

function useDraftSaver(a: SaverArgs) {
  const { client, artifactId, draftId, pending, latest, revision, savedRevision, ready, alive, setStatus, setError, setContent, toaster } =
    a;
  const chain = useRef<Promise<void>>(Promise.resolve());
  const publishingRef = useRef(false);
  const [publishing, setPublishing] = useState(false);
  const afterSaved = useCallback(() => {
    unsavedDrafts.delete(draftKey(draftId.current, artifactId));
    draftsChanged();
  }, [artifactId, draftId]);
  const persist = useCallback(
    (force = false): Promise<void> => {
      const ctx: SaveContext = {
        client,
        artifactId,
        draftId,
        revision,
        savedRevision,
        latest,
        alive,
        setStatus,
        setError,
        onSaved: afterSaved,
      };
      const next = chain.current.then(() => saveOnce(ctx, force));
      chain.current = next.catch(() => undefined);
      return next;
    },
    [client, artifactId, draftId, revision, savedRevision, latest, alive, setStatus, setError, afterSaved],
  );
  const change = useCallback(
    (patch: Partial<DraftContent>) => {
      if (!ready.current || publishingRef.current) return;
      latest.current = { ...latest.current, ...patch };
      revision.current += 1;
      setContent(latest.current);
      cancelPending(pending);
      pending.current = setTimeout(() => {
        pending.current = undefined;
        void persist().catch(() => undefined);
      }, SAVE_AFTER_MS);
    },
    [persist, pending, latest, revision, ready, setContent],
  );
  const flush = useCallback(async () => {
    cancelPending(pending);
    await persist();
  }, [pending, persist]);
  const publish = useCallback(async () => {
    if (!ready.current) throw new Error("Draft is not ready yet");
    if (publishingRef.current) throw new Error("Draft is already publishing");
    publishingRef.current = true;
    setPublishing(true);
    try {
      return await publishDraft({ client, draftId, pending, latest, revision, alive, setContent, persist });
    } finally {
      publishingRef.current = false;
      if (alive.current) setPublishing(false);
    }
  }, [client, draftId, latest, revision, ready, alive, setContent, pending, persist]);
  const discardAll = useCallback(async () => {
    if (publishingRef.current) return;
    await discard(client, draftId, pending, chain, revision, savedRevision);
  }, [client, draftId, pending, chain, revision, savedRevision]);
  const onFail = useCallback(
    (e: unknown) => {
      unsavedDrafts.set(draftKey(draftId.current, artifactId), { content: latest.current, error: e });
      toaster.show("Draft not saved — open the editor to retry.");
    },
    [artifactId, draftId, latest, toaster],
  );
  useFlushOnUnmount(flush, onFail, alive);
  return { change, flush, publish, discard: discardAll, publishing };
}

/** A canvas draft, autosaved; saves run one at a time and flush on unmount, so navigating away never drops work. */
export function useDraft(artifactId?: string, startDraft?: string) {
  const { client, toaster } = useServices();
  const [content, setContent] = useState<DraftContent>({ title: "", body: "", files: [] });
  const [status, setStatus] = useState<DraftStatus>("loading");
  const [error, setError] = useState<unknown>(null);
  const [attempt, setAttempt] = useState(0);
  const draftId = useRef<string | undefined>(undefined);
  const pending = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const latest = useRef(content);
  const revision = useRef(0);
  const savedRevision = useRef(0);
  const ready = useRef(false);
  const alive = useRef(true);
  const settle = useCallback((c: DraftContent, next: DraftStatus, e?: unknown) => {
    setError(e ?? null);
    setContent(c);
    setStatus(next);
  }, []);
  useStartingDraft({ client, artifactId, startDraft, attempt, draftId, latest, revision, savedRevision, ready, settle });
  const reload = useCallback(() => {
    setError(null);
    setStatus("loading");
    setAttempt((n) => n + 1);
  }, []);
  const saver = useDraftSaver({
    client,
    artifactId,
    draftId,
    pending,
    latest,
    revision,
    savedRevision,
    ready,
    alive,
    setStatus,
    setError,
    setContent,
    toaster,
  });
  return { content, status, error, reload, ...saver, hasDraft: () => !!draftId.current };
}
