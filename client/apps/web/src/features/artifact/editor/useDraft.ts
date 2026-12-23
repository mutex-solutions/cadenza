import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
import { discardDraft, isGone, OTHER_DRAFT, replaceOtherDraft, saveDraft, type DraftPlace } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { Toaster } from "@cadenza/ui-web";
import { draftsChanged } from "../../../app/drafts.ts";
import { useServices } from "../../../app/services.tsx";
import { draftOwner, keepUnsaved, takeUnsaved, type DraftContent } from "./unsavedDrafts.ts";

export type DraftStatus = "loading" | "load-error" | "clean" | "restored" | "saving" | "saved" | "error";

const SAVE_AFTER_MS = 800;

/** The canvas comes first: its draft may be another one when the editor reopens. */
function draftKey({ draftId, artifactId, other }: DraftPlace): string {
  const canvas = artifactId ?? other?.artifactId;
  return canvas ? `a:${canvas}` : draftId ? `d:${draftId}` : "new";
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
  place: MutableRefObject<DraftPlace>;
  latest: MutableRefObject<DraftContent>;
  revision: MutableRefObject<number>;
  savedRevision: MutableRefObject<number>;
  ready: MutableRefObject<boolean>;
  settle: (content: DraftContent, status: DraftStatus, error?: unknown) => void;
}

/** Loads the starting point, or an unsaved snapshot for retry; a late answer is dropped. */
function useStartingDraft(o: LoadContext): void {
  const { client, artifactId, startDraft, attempt, place, latest, revision, savedRevision, ready, settle } = o;
  useEffect(() => {
    let live = true;
    ready.current = false;
    const recover = (at: DraftPlace): boolean => {
      const saved = takeUnsaved(draftKey(at));
      if (!saved) return false;
      place.current = saved.place;
      revision.current = 1;
      savedRevision.current = 0;
      latest.current = saved.content;
      ready.current = true;
      settle(saved.content, "error", saved.error);
      return true;
    };
    startingPoint(client, artifactId, startDraft).then(
      (s) => {
        if (!live || recover({ draftId: s.draftId, artifactId })) return;
        place.current = { draftId: s.draftId, artifactId };
        revision.current = 0;
        savedRevision.current = 0;
        latest.current = s.content;
        ready.current = true;
        settle(s.content, s.draftId ? "restored" : "clean");
      },
      (e: unknown) => {
        if (!live) return;
        if (isGone(e) && recover({ draftId: startDraft, artifactId })) return;
        ready.current = false;
        settle(latest.current, "load-error", e);
      },
    );
    return () => {
      live = false;
    };
  }, [client, artifactId, startDraft, attempt, place, latest, revision, savedRevision, ready, settle]);
}

interface SaveContext {
  client: Client;
  /** Whose text this is (draftOwner). */
  owner: number;
  place: MutableRefObject<DraftPlace>;
  revision: MutableRefObject<number>;
  savedRevision: MutableRefObject<number>;
  latest: MutableRefObject<DraftContent>;
  alive: MutableRefObject<boolean>;
  setStatus: (s: DraftStatus) => void;
  setError: (e: unknown) => void;
  onSaved: () => void;
}

/** Saves one snapshot with send; marks only the revision it sent as saved. */
async function saveOnce(ctx: SaveContext, force: boolean, send: typeof saveDraft): Promise<void> {
  if (!force && ctx.revision.current <= ctx.savedRevision.current) return;
  // Sent now, it would land in the account of whoever signed in since.
  if (ctx.owner !== draftOwner()) throw new Error("Someone else is signed in now");
  const rev = ctx.revision.current;
  const snapshot = ctx.latest.current;
  if (ctx.alive.current) ctx.setStatus("saving");
  try {
    ctx.place.current = await send(ctx.client, ctx.place.current, snapshot);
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
  place: MutableRefObject<DraftPlace>;
  pending: MutableRefObject<ReturnType<typeof setTimeout> | undefined>;
  latest: MutableRefObject<DraftContent>;
  revision: MutableRefObject<number>;
  savedRevision: MutableRefObject<number>;
  ready: MutableRefObject<boolean>;
  alive: MutableRefObject<boolean>;
  setStatus: (s: DraftStatus) => void;
  setError: (e: unknown) => void;
  setContent: (c: DraftContent) => void;
  setOther: (other: boolean) => void;
  setAsNew: (asNew: boolean) => void;
  toaster: Toaster;
}

interface PublishArgs {
  client: Client;
  place: MutableRefObject<DraftPlace>;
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
  if (a.place.current.other) throw new Error(OTHER_DRAFT.first);
  const out = await a.client.call("draft-publish", { params: { id: a.place.current.draftId ?? "" } });
  draftsChanged();
  return out;
}

/** Throws the draft away; what was typed is not saved again on the way out, even if the server fails. */
async function discard(
  client: Client,
  place: MutableRefObject<DraftPlace>,
  pending: MutableRefObject<ReturnType<typeof setTimeout> | undefined>,
  chain: MutableRefObject<Promise<void>>,
  revision: MutableRefObject<number>,
  savedRevision: MutableRefObject<number>,
): Promise<void> {
  cancelPending(pending);
  await chain.current;
  try {
    if (place.current.draftId) await discardDraft(client, place.current.draftId);
  } finally {
    savedRevision.current = revision.current;
  }
  place.current = { ...place.current, draftId: undefined };
  draftsChanged();
}

function useDraftSaver(a: SaverArgs) {
  const {
    client,
    place,
    pending,
    latest,
    revision,
    savedRevision,
    ready,
    alive,
    setStatus,
    setError,
    setContent,
    setOther,
    setAsNew,
    toaster,
  } = a;
  const [owner] = useState(draftOwner);
  const chain = useRef<Promise<void>>(Promise.resolve());
  const publishingRef = useRef(false);
  const [publishing, setPublishing] = useState(false);
  const afterSaved = useCallback(() => {
    takeUnsaved(draftKey(place.current));
    setOther(!!place.current.other);
    draftsChanged();
  }, [place, setOther]);
  const persist = useCallback(
    (force = false, send = saveDraft): Promise<void> => {
      const ctx: SaveContext = {
        client,
        owner,
        place,
        revision,
        savedRevision,
        latest,
        alive,
        setStatus,
        setError,
        onSaved: afterSaved,
      };
      const next = chain.current.then(() => saveOnce(ctx, force, send));
      chain.current = next.catch(() => undefined);
      return next;
    },
    [client, owner, place, revision, savedRevision, latest, alive, setStatus, setError, afterSaved],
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
      return await publishDraft({ client, place, pending, latest, revision, alive, setContent, persist });
    } finally {
      publishingRef.current = false;
      if (alive.current) setPublishing(false);
    }
  }, [client, place, latest, revision, ready, alive, setContent, pending, persist]);
  const discardAll = useCallback(async () => {
    if (publishingRef.current) return;
    await discard(client, place, pending, chain, revision, savedRevision);
  }, [client, place, pending, chain, revision, savedRevision]);
  const keepAsNew = useCallback(async () => {
    await chain.current;
    place.current = { draftId: place.current.draftId };
    setOther(false);
    setAsNew(true);
  }, [place, setOther, setAsNew]);
  const replaceOther = useCallback(async () => {
    cancelPending(pending);
    await persist(true, replaceOtherDraft);
  }, [pending, persist]);
  const onFail = useCallback(
    (e: unknown) => {
      const kept = keepUnsaved(owner, draftKey(place.current), { place: place.current, content: latest.current, error: e });
      if (kept) toaster.show("Draft not saved — open the editor to retry.");
    },
    [owner, place, latest, toaster],
  );
  useFlushOnUnmount(flush, onFail, alive);
  return { change, flush, publish, discard: discardAll, keepAsNew, replaceOther, publishing };
}

/** A canvas draft, autosaved; saves run one at a time and flush on unmount, so navigating away never drops work. */
export function useDraft(artifactId?: string, startDraft?: string) {
  const { client, toaster } = useServices();
  const [content, setContent] = useState<DraftContent>({ title: "", body: "", files: [] });
  const [status, setStatus] = useState<DraftStatus>("loading");
  const [error, setError] = useState<unknown>(null);
  const [attempt, setAttempt] = useState(0);
  const [other, setOther] = useState(false);
  const [asNew, setAsNew] = useState(false);
  const place = useRef<DraftPlace>({ artifactId });
  const pending = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const latest = useRef(content);
  const revision = useRef(0);
  const savedRevision = useRef(0);
  const ready = useRef(false);
  const alive = useRef(true);
  const settle = useCallback((c: DraftContent, next: DraftStatus, e?: unknown) => {
    setError(e ?? null);
    setContent(c);
    setOther(!!place.current.other);
    setAsNew(!place.current.artifactId && !place.current.other);
    setStatus(next);
  }, []);
  useStartingDraft({ client, artifactId, startDraft, attempt, place, latest, revision, savedRevision, ready, settle });
  const reload = useCallback(() => {
    setError(null);
    setStatus("loading");
    setAttempt((n) => n + 1);
  }, []);
  const saver = useDraftSaver({
    client,
    place,
    pending,
    latest,
    revision,
    savedRevision,
    ready,
    alive,
    setStatus,
    setError,
    setContent,
    setOther,
    setAsNew,
    toaster,
  });
  return { content, status, error, reload, ...saver, other, asNew, hasDraft: () => !!place.current.draftId };
}
