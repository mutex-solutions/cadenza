import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
import { DraftConflict, DraftHold, type DraftChoice, type DraftText } from "@cadenza/app-state";
import { outlivesPage, type Client } from "@cadenza/app-transport";
import type { Toaster } from "@cadenza/ui-web";
import { draftsChanged } from "../../../app/drafts.ts";
import { useServices } from "../../../app/services.tsx";
import { askBeforeLeaving, draftOwner, keepUnsaved, takeUnsaved } from "./unsavedDrafts.ts";

export type DraftStatus = "loading" | "load-error" | "clean" | "restored" | "saving" | "saved" | "error" | "conflict";

const SAVE_AFTER_MS = 800;

/** The canvas comes first: its draft may be another one when the editor reopens. */
function draftKey(draftId: string | undefined, artifactId: string | undefined): string {
  return artifactId ? `a:${artifactId}` : draftId ? `d:${draftId}` : "new";
}

/** What the editor's parts share: the text, how much of it is saved, and its hold on the server's draft. */
interface Editing {
  hold: MutableRefObject<DraftHold>;
  latest: MutableRefObject<DraftText>;
  /** Counts the edits. */
  revision: MutableRefObject<number>;
  /** The edits the server has. */
  savedRevision: MutableRefObject<number>;
  ready: MutableRefObject<boolean>;
  alive: MutableRefObject<boolean>;
}

type Settle = (content: DraftText, status: DraftStatus, error?: unknown) => void;

interface LoadContext {
  client: Client;
  artifactId?: string;
  startDraft?: string;
  attempt: number;
  editing: Editing;
  settle: Settle;
}

/** Loads the starting point, or an unsaved snapshot for retry; a late answer is dropped. */
function useStartingDraft({ client, artifactId, startDraft, attempt, editing, settle }: LoadContext): void {
  useEffect(() => {
    let live = true;
    const { hold, latest, revision, savedRevision, ready } = editing;
    ready.current = false;
    const show = (to: DraftHold, text: DraftText, unsaved: boolean, status: DraftStatus, error?: unknown) => {
      hold.current = to;
      latest.current = text;
      revision.current = unsaved ? 1 : 0;
      savedRevision.current = 0;
      ready.current = true;
      settle(text, status, error);
    };
    const start = async () => {
      // After the effect has settled, so a first run undone at once (StrictMode) takes nothing.
      await Promise.resolve();
      if (!live) return;
      const kept = takeUnsaved(draftKey(startDraft, artifactId));
      if (kept) {
        if (kept.hold.conflict) return show(kept.hold, kept.content, true, "conflict");
        return show(kept.hold, kept.content, true, "error", kept.error);
      }
      const fresh = new DraftHold(client, artifactId);
      const { text } = await fresh.open(startDraft);
      if (live) show(fresh, text, false, fresh.id ? "restored" : "clean");
    };
    start().catch((e: unknown) => {
      if (live) settle(latest.current, "load-error", e);
    });
    return () => {
      live = false;
    };
  }, [client, artifactId, startDraft, attempt, editing, settle]);
}

interface SaveContext {
  editing: Editing;
  /** Whose text this is (draftOwner). */
  owner: number;
  setStatus: (s: DraftStatus) => void;
  setError: (e: unknown) => void;
  onSaved: () => void;
}

/** Saves one snapshot; marks only the revision it sent as saved. */
async function saveOnce(ctx: SaveContext, force: boolean): Promise<void> {
  const { hold, latest, revision, savedRevision, alive } = ctx.editing;
  if (!force && revision.current <= savedRevision.current) return;
  // Sent now, it would land in the account of whoever signed in since.
  if (ctx.owner !== draftOwner()) throw new Error("Someone else is signed in now");
  const rev = revision.current;
  if (alive.current && !hold.current.conflict) ctx.setStatus("saving");
  try {
    await hold.current.save(latest.current);
    if (rev > savedRevision.current) savedRevision.current = rev;
    if (alive.current) {
      ctx.setError(null);
      ctx.setStatus(revision.current > savedRevision.current ? "saving" : "saved");
    }
    ctx.onSaved();
  } catch (e) {
    if (alive.current) {
      const conflict = e instanceof DraftConflict;
      ctx.setError(conflict ? null : e);
      ctx.setStatus(conflict ? "conflict" : "error");
    }
    throw e;
  }
}

type Pending = MutableRefObject<ReturnType<typeof setTimeout> | undefined>;

function cancelPending(pending: Pending): void {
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

/**
 * Saves what is left when the page is hidden, reloaded or closed: the request outlives the page. Where it can't be
 * relied on (a save is still under way or has failed, the text is too long, a new canvas would open empty) the
 * browser asks first.
 */
function useSaveOnLeaving(
  { hold, latest, revision, savedRevision }: Editing,
  owner: number,
  troubled: MutableRefObject<boolean>,
  flush: () => Promise<void>,
): void {
  useEffect(() => {
    const unsaved = () => owner === draftOwner() && revision.current > savedRevision.current;
    const save = () => {
      if (unsaved()) void flush().catch(() => undefined);
    };
    const onHidden = () => {
      if (document.visibilityState === "hidden") save();
    };
    const ask = (e: BeforeUnloadEvent) => {
      if (unsaved() && (troubled.current || !hold.current.id || !outlivesPage(latest.current))) askBeforeLeaving(e);
      save();
    };
    window.addEventListener("beforeunload", ask);
    window.addEventListener("pagehide", save);
    document.addEventListener("visibilitychange", onHidden);
    return () => {
      window.removeEventListener("beforeunload", ask);
      window.removeEventListener("pagehide", save);
      document.removeEventListener("visibilitychange", onHidden);
    };
  }, [hold, latest, revision, savedRevision, owner, troubled, flush]);
}

interface SaverArgs {
  client: Client;
  artifactId?: string;
  editing: Editing;
  pending: Pending;
  settle: Settle;
  setStatus: (s: DraftStatus) => void;
  setError: (e: unknown) => void;
  setContent: (c: DraftText) => void;
  toaster: Toaster;
}

type PublishArgs = Pick<SaverArgs, "client" | "editing" | "pending" | "setContent"> & { persist: (force?: boolean) => Promise<void> };

async function publishDraft({ client, editing, pending, setContent, persist }: PublishArgs) {
  const { hold, latest, revision, alive } = editing;
  if (!latest.current.title.trim()) {
    latest.current = { ...latest.current, title: "Untitled canvas" };
    revision.current += 1;
    if (alive.current) setContent(latest.current);
  }
  cancelPending(pending);
  await persist(true);
  const out = await client.call("draft-publish", { params: { id: hold.current.id ?? "" } });
  draftsChanged();
  return out;
}

/** Throws the draft away; what was typed is not saved again on the way out, even if the server fails. */
async function discard(
  { hold, revision, savedRevision }: Editing,
  pending: Pending,
  chain: MutableRefObject<Promise<void>>,
): Promise<void> {
  cancelPending(pending);
  await chain.current;
  try {
    await hold.current.discard();
    savedRevision.current = revision.current;
  } catch (e) {
    // Changed elsewhere, the text stays in the editor until the person has chosen.
    if (!(e instanceof DraftConflict)) savedRevision.current = revision.current;
    throw e;
  }
  draftsChanged();
}

interface WaysOutArgs extends Pick<SaverArgs, "editing" | "pending" | "settle" | "setStatus"> {
  chain: MutableRefObject<Promise<void>>;
  troubled: MutableRefObject<boolean>;
  publishingRef: MutableRefObject<boolean>;
  persist: () => Promise<void>;
}

/** Throwing the draft away, and the choice when it was changed in two places. */
function useWaysOut({ editing, pending, chain, troubled, publishingRef, settle, setStatus, persist }: WaysOutArgs) {
  const { hold, latest, revision, savedRevision } = editing;
  const discardDraft = useCallback(async () => {
    if (publishingRef.current) return;
    try {
      await discard(editing, pending, chain);
    } catch (e) {
      if (e instanceof DraftConflict) {
        // Counted as unsaved, so leaving now keeps it.
        revision.current += 1;
        setStatus("conflict");
      }
      throw e;
    }
  }, [editing, pending, chain, publishingRef, revision, setStatus]);
  /** Settles a draft changed in two places; returns the id of the new draft when both are kept. */
  const choose = useCallback(
    async (choice: DraftChoice): Promise<string | undefined> => {
      cancelPending(pending);
      await chain.current;
      const text = hold.current.settle(choice, latest.current);
      if (choice === "theirs") {
        latest.current = text;
        savedRevision.current = revision.current;
        troubled.current = false;
        settle(text, "restored");
        return undefined;
      }
      revision.current += 1;
      await persist();
      return choice === "both" ? hold.current.id : undefined;
    },
    [hold, latest, pending, chain, troubled, persist, revision, savedRevision, settle],
  );
  return { discard: discardDraft, choose };
}

function useDraftSaver({ client, artifactId, editing, pending, settle, setStatus, setError, setContent, toaster }: SaverArgs) {
  const { hold, latest, revision, ready, alive } = editing;
  const [owner] = useState(draftOwner);
  const chain = useRef<Promise<void>>(Promise.resolve());
  /** A save is under way, or the last one failed. */
  const troubled = useRef(false);
  const publishingRef = useRef(false);
  const [publishing, setPublishing] = useState(false);
  const afterSaved = useCallback(() => {
    takeUnsaved(draftKey(hold.current.id, artifactId));
    draftsChanged();
  }, [artifactId, hold]);
  const persist = useCallback(
    (force = false): Promise<void> => {
      const next = chain.current.then(async () => {
        troubled.current = true;
        await saveOnce({ editing, owner, setStatus, setError, onSaved: afterSaved }, force);
        troubled.current = false;
      });
      chain.current = next.catch(() => undefined);
      return next;
    },
    [editing, owner, setStatus, setError, afterSaved],
  );
  const change = useCallback(
    (patch: Partial<DraftText>) => {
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
      return await publishDraft({ client, editing, pending, setContent, persist });
    } finally {
      publishingRef.current = false;
      if (alive.current) setPublishing(false);
    }
  }, [client, editing, ready, alive, setContent, pending, persist]);
  const { discard: discardAll, choose } = useWaysOut({ editing, pending, chain, troubled, publishingRef, settle, setStatus, persist });
  const onFail = useCallback(
    (e: unknown) => {
      const kept = keepUnsaved(owner, draftKey(hold.current.id, artifactId), { content: latest.current, error: e, hold: hold.current });
      if (kept) toaster.show("Draft not saved — open the editor to retry.");
    },
    [owner, artifactId, hold, latest, toaster],
  );
  useSaveOnLeaving(editing, owner, troubled, flush);
  useFlushOnUnmount(flush, onFail, alive);
  return { change, flush, publish, discard: discardAll, choose, publishing };
}

/** A canvas draft, autosaved; saves run one at a time and flush on leaving, so navigating away never drops work. */
export function useDraft(artifactId?: string, startDraft?: string) {
  const { client, toaster } = useServices();
  const [content, setContent] = useState<DraftText>({ title: "", body: "", files: [] });
  const [status, setStatus] = useState<DraftStatus>("loading");
  const [error, setError] = useState<unknown>(null);
  const [attempt, setAttempt] = useState(0);
  const [first] = useState(() => new DraftHold(client, artifactId));
  const pending: Pending = useRef(undefined);
  const refs = {
    hold: useRef(first),
    latest: useRef(content),
    revision: useRef(0),
    savedRevision: useRef(0),
    ready: useRef(false),
    alive: useRef(true),
  };
  // The refs never change, so neither does the object that carries them.
  const [editing] = useState<Editing>(refs);
  const settle: Settle = useCallback((c, next, e) => {
    setError(e ?? null);
    setContent(c);
    setStatus(next);
  }, []);
  useStartingDraft({ client, artifactId, startDraft, attempt, editing, settle });
  const reload = useCallback(() => {
    setError(null);
    setStatus("loading");
    setAttempt((n) => n + 1);
  }, []);
  const saver = useDraftSaver({ client, artifactId, editing, pending, settle, setStatus, setError, setContent, toaster });
  return { content, status, error, reload, ...saver, hasDraft: () => !!editing.hold.current.id };
}
