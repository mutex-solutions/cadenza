import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
import {
  addsVersion,
  DraftConflict,
  DraftHold,
  draftKey,
  openDraft,
  SaveAgain,
  unsavedWords,
  type DraftChoice,
  type DraftText,
} from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { Toaster } from "@cadenza/ui-web";
import { draftsChanged } from "../../../app/drafts.ts";
import { useServices, type Services } from "../../../app/services.tsx";
import {
  askBeforeLeaving,
  doneWithUnsaved,
  draftOwner,
  isHere,
  keepUnsaved,
  lookElsewhere,
  newSlot,
  shelveUnsaved,
  takeUnsaved,
  watchUnsaved,
  type DraftOwner,
} from "./unsavedDrafts.ts";

export type DraftStatus = "loading" | "load-error" | "clean" | "restored" | "saving" | "saved" | "error" | "conflict";

const SAVE_AFTER_MS = 800;
/** Text not saved for this long goes into the browser's storage too, in case the tab closes. */
const SHELVE_AFTER_MS = 2000;

/** What the editor's parts share: the text, how much of it is saved, and its hold on the server's draft. */
interface Editing {
  /** Whose text this is (draftOwner). */
  owner: DraftOwner;
  /** Where the browser keeps it while it is not saved. */
  slot: MutableRefObject<string>;
  /** Puts it there now. */
  shelve: () => void;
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
  /** Runs once text that was not saved is on the screen again, with the save still on its way. */
  onKept: (saving?: Promise<unknown>) => void;
}

/** Loads the starting point, or an unsaved snapshot for retry; a late answer is dropped. */
function useStartingDraft({ client, artifactId, startDraft, attempt, editing, settle, onKept }: LoadContext): void {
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
    let stop = () => {};
    const start = async () => {
      // After the effect has settled, so a first run undone at once (StrictMode) takes nothing.
      await lookElsewhere();
      if (!live) return;
      const kept = takeUnsaved(editing.owner, draftKey(startDraft, artifactId), client);
      if (kept) {
        editing.slot.current = kept.slot;
        if (kept.hold.blocked) return show(kept.hold, kept.content, true, "conflict");
        show(kept.hold, kept.content, true, "error", kept.error);
        return onKept(kept.saving);
      }
      const fresh = new DraftHold(client, artifactId);
      stop = openDraft(
        fresh,
        startDraft,
        ({ text }) => show(fresh, text, false, fresh.id ? "restored" : "clean"),
        (e) => settle(latest.current, "load-error", e),
      );
    };
    void start();
    return () => {
      live = false;
      stop();
    };
  }, [client, artifactId, startDraft, attempt, editing, settle, onKept]);
}

interface SaveContext {
  editing: Editing;
  setContent: (c: DraftText) => void;
  setStatus: (s: DraftStatus) => void;
  setError: (e: unknown) => void;
  onSaved: () => void;
  again: MutableRefObject<SaveAgain | undefined>;
}

/** Saves one snapshot; marks only the revision it sent as saved. */
async function saveOnce(ctx: SaveContext, force: boolean): Promise<void> {
  const { hold, latest, revision, savedRevision, alive } = ctx.editing;
  if (!force && revision.current <= savedRevision.current) return;
  // Sent now, it would land in the account of whoever signed in since.
  if (!isHere(ctx.editing.owner)) throw new Error("Someone else is signed in now");
  const rev = revision.current;
  const { owner, slot, shelve } = ctx.editing;
  if (alive.current && !hold.current.blocked) ctx.setStatus("saving");
  try {
    await hold.current.saveEditor(latest, ctx.setContent);
    if (rev > savedRevision.current) savedRevision.current = rev;
    ctx.again.current?.saved();
    if (revision.current <= savedRevision.current) doneWithUnsaved(owner, slot.current);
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
      shelve();
      ctx.again.current?.failed(e);
    }
    throw e;
  }
}

type Pending = MutableRefObject<ReturnType<typeof setTimeout> | undefined>;

function cancelPending(pending: Pending): void {
  clearTimeout(pending.current);
  pending.current = undefined;
}

/**
 * Flushes a pending save when the editor unmounts; a failure keeps the snapshot for retry. Until the server has the text,
 * the browser's storage does, and the browser asks before the page goes.
 */
function useFlushOnUnmount(
  { owner, revision, savedRevision, shelve, alive }: Editing,
  flush: () => Promise<void>,
  onFail: (e: unknown) => void,
) {
  const leave = () => {
    alive.current = false;
    if (isHere(owner) && revision.current > savedRevision.current) {
      shelve();
      window.addEventListener("beforeunload", askBeforeLeaving);
    }
    void flush().catch(onFail).finally(watchUnsaved);
  };
  const ref = useRef(leave);
  ref.current = leave;
  useEffect(() => {
    alive.current = true;
    return () => ref.current();
  }, [alive]);
}

/**
 * Saves what is left when the page is hidden, reloaded or closed. Before a reload or close the browser asks as well: the
 * server may refuse the save, and once the page is gone nobody is there to choose.
 */
function useSaveOnLeaving({ owner, revision, savedRevision, shelve }: Editing, flush: () => Promise<void>): void {
  useEffect(() => {
    const unsaved = () => isHere(owner) && revision.current > savedRevision.current;
    const save = () => {
      if (!unsaved()) return;
      shelve();
      void flush().catch(() => undefined);
    };
    const onHidden = () => {
      if (document.visibilityState === "hidden") save();
    };
    const ask = (e: BeforeUnloadEvent) => {
      if (unsaved()) askBeforeLeaving(e);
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
  }, [revision, savedRevision, owner, shelve, flush]);
}

interface SaverArgs {
  sync: Services["sync"];
  artifactId?: string;
  editing: Editing;
  pending: Pending;
  settle: Settle;
  setStatus: (s: DraftStatus) => void;
  setError: (e: unknown) => void;
  setContent: (c: DraftText) => void;
  toaster: Toaster;
  /** The hold has a question now, or another one: draw it. */
  asked: () => void;
}

type PublishArgs = Pick<SaverArgs, "editing" | "pending" | "setContent"> & { persist: (force?: boolean) => Promise<void> };

async function publishDraft({ editing, pending, setContent, persist }: PublishArgs) {
  const { hold, latest, revision, alive } = editing;
  if (!latest.current.title.trim()) {
    latest.current = { ...latest.current, title: "Untitled canvas" };
    revision.current += 1;
    if (alive.current) setContent(latest.current);
  }
  cancelPending(pending);
  await persist(true);
  try {
    return await hold.current.publish(latest.current, () => persist(true));
  } catch (e) {
    // The draft was gone, and saving the text again failed.
    if (!hold.current.has(latest.current)) revision.current += 1;
    throw e;
  } finally {
    draftsChanged();
  }
}

/** Throws the draft away; what was typed is not saved again on the way out, even if the server fails. */
async function discard(
  { hold, revision, savedRevision, owner, slot }: Editing,
  pending: Pending,
  chain: MutableRefObject<Promise<void>>,
): Promise<void> {
  cancelPending(pending);
  await chain.current;
  try {
    await hold.current.discard();
    savedRevision.current = revision.current;
    doneWithUnsaved(owner, slot.current);
  } catch (e) {
    // Changed elsewhere, the text stays in the editor until the person has chosen.
    if (!(e instanceof DraftConflict)) {
      savedRevision.current = revision.current;
      doneWithUnsaved(owner, slot.current);
    }
    throw e;
  }
  draftsChanged();
}

interface WaysOutArgs extends Pick<SaverArgs, "editing" | "pending" | "settle" | "asked"> {
  chain: MutableRefObject<Promise<void>>;
  publishingRef: MutableRefObject<boolean>;
  /** The text is being thrown away: nothing is added to it, not even a file whose upload ends now. */
  dropping: MutableRefObject<boolean>;
  metAnother: (e: unknown) => void;
  persist: () => Promise<void>;
}

/** Throwing the draft away, and the choice when it was changed in two places. */
function useWaysOut({ editing, pending, chain, publishingRef, dropping, metAnother, settle, persist, asked }: WaysOutArgs) {
  const { hold, latest, revision, savedRevision, owner, slot } = editing;
  const discardDraft = useCallback(async () => {
    if (publishingRef.current) return;
    dropping.current = true;
    try {
      await discard(editing, pending, chain);
    } catch (e) {
      metAnother(e);
      throw e;
    } finally {
      dropping.current = false;
    }
  }, [editing, pending, chain, publishingRef, dropping, metAnother]);
  /** Settles a draft changed in two places; returns the id of the new draft when both are kept. */
  const choose = useCallback(
    async (choice: DraftChoice): Promise<string | undefined> => {
      cancelPending(pending);
      dropping.current = choice === "theirs";
      let text: DraftText;
      try {
        await chain.current;
        text = await hold.current.settle(choice, latest.current);
      } catch (e) {
        metAnother(e);
        throw e;
      } finally {
        dropping.current = false;
      }
      if (choice === "theirs") {
        latest.current = text;
        savedRevision.current = revision.current;
        doneWithUnsaved(owner, slot.current);
        settle(text, hold.current.id ? "restored" : "clean");
        draftsChanged();
        return undefined;
      }
      if (text !== latest.current) {
        latest.current = text;
        settle(text, "saving");
      }
      revision.current += 1;
      asked();
      await persist();
      return choice === "both" ? hold.current.id : undefined;
    },
    [hold, latest, pending, chain, dropping, persist, metAnother, revision, savedRevision, owner, slot, settle, asked],
  );
  return { discard: discardDraft, choose };
}

/** Puts the text in the browser's storage a little after typing, unless it is saved by then. */
function useShelveSoon({ revision, savedRevision, shelve }: Editing): () => void {
  const due: Pending = useRef(undefined);
  useEffect(() => () => cancelPending(due), []);
  return useCallback(() => {
    due.current ??= setTimeout(() => {
      due.current = undefined;
      if (revision.current > savedRevision.current) shelve();
    }, SHELVE_AFTER_MS);
  }, [revision, savedRevision, shelve]);
}

interface AgainArgs extends Pick<WaysOutArgs, "chain" | "publishingRef"> {
  sync: Services["sync"];
  again: SaveContext["again"];
  flush: () => Promise<void>;
}

/** Saves once more when the connection is back or after a pause, and at once text kept from before (the returned function). */
function useSaveAgain({ sync, again, flush, chain, publishingRef }: AgainArgs): LoadContext["onKept"] {
  useEffect(() => {
    const saver = new SaveAgain(sync, () => {
      if (!publishingRef.current) void flush().catch(() => undefined);
    });
    again.current = saver;
    return () => {
      saver.stop();
      again.current = undefined;
    };
  }, [sync, again, flush, publishingRef]);
  return useCallback(
    (saving) => {
      if (saving) chain.current = saving.then(() => undefined);
      void flush().catch(() => undefined);
    },
    [chain, flush],
  );
}

/** Leaving saves the text; when that fails it is kept for another try, and the person hears it. */
function useKeepingUnsaved(
  { artifactId, editing, toaster }: Pick<SaverArgs, "artifactId" | "editing" | "toaster">,
  flush: () => Promise<void>,
) {
  const { owner, hold, latest, slot } = editing;
  const onFail = useCallback(
    (e: unknown) => {
      const key = draftKey(hold.current.id, artifactId);
      const kept = keepUnsaved(owner, key, { content: latest.current, error: e, hold: hold.current }, slot.current);
      if (kept) toaster.show(unsavedWords.later(e));
    },
    [owner, artifactId, hold, latest, slot, toaster],
  );
  useSaveOnLeaving(editing, flush);
  useFlushOnUnmount(editing, flush, onFail);
}

function useDraftSaver({ sync, artifactId, editing, pending, settle, setStatus, setError, setContent, toaster, asked }: SaverArgs) {
  const { hold, latest, revision, ready, alive, shelve } = editing;
  const chain = useRef<Promise<void>>(Promise.resolve());
  const again = useRef<SaveAgain | undefined>(undefined);
  const shelveSoon = useShelveSoon(editing);
  const publishingRef = useRef(false);
  const dropping = useRef(false);
  const [publishing, setPublishing] = useState(false);
  /** Publishing or discarding met another text: the person chooses, and this one, when it is nowhere else, counts as unsaved until then. */
  const metAnother = useCallback(
    (e: unknown) => {
      if (!(e instanceof DraftConflict)) return;
      asked();
      // Over a newer version the text is saved all the same.
      if (hold.current.has(latest.current)) return;
      revision.current += 1;
      setStatus("conflict");
      shelve();
    },
    [hold, latest, revision, setStatus, shelve, asked],
  );
  const persist = useCallback(
    (force = false): Promise<void> => {
      const next = chain.current.then(() => saveOnce({ editing, setContent, setStatus, setError, onSaved: draftsChanged, again }, force));
      chain.current = next.catch(() => undefined);
      return next;
    },
    [editing, setContent, setStatus, setError],
  );
  const change = useCallback(
    (patch: Partial<DraftText>) => {
      if (!ready.current || publishingRef.current || dropping.current) return;
      latest.current = { ...latest.current, ...patch };
      revision.current += 1;
      setContent(latest.current);
      shelveSoon();
      cancelPending(pending);
      pending.current = setTimeout(() => {
        pending.current = undefined;
        void persist().catch(() => undefined);
      }, SAVE_AFTER_MS);
    },
    [persist, pending, latest, revision, ready, setContent, shelveSoon],
  );
  const flush = useCallback(async () => {
    cancelPending(pending);
    await persist();
  }, [pending, persist]);
  const onKept = useSaveAgain({ sync, again, flush, chain, publishingRef });
  const publish = useCallback(async () => {
    if (!ready.current) throw new Error("Draft is not ready yet");
    if (publishingRef.current) throw new Error("Draft is already publishing");
    publishingRef.current = true;
    setPublishing(true);
    try {
      return await publishDraft({ editing, pending, setContent, persist });
    } catch (e) {
      metAnother(e);
      throw e;
    } finally {
      publishingRef.current = false;
      if (alive.current) setPublishing(false);
    }
  }, [editing, ready, alive, setContent, pending, persist, metAnother]);
  /** The person sees why Publish stopped. */
  const told = useCallback(() => hold.current.told(), [hold]);
  const { discard: discardAll, choose } = useWaysOut({
    editing,
    pending,
    chain,
    publishingRef,
    dropping,
    metAnother,
    settle,
    persist,
    asked,
  });
  useKeepingUnsaved({ artifactId, editing, toaster }, flush);
  return { change, flush, onKept, publish, told, discard: discardAll, choose, publishing };
}

type NewVersionsArgs = Pick<SaverArgs, "editing" | "settle" | "toaster" | "asked">;

/**
 * Hears of a version added while the editor is open, or since the draft in it was begun: a text nobody wrote on yet is
 * replaced by the new one, with a message, and written text becomes a question. Publish looks again by itself.
 */
function useNewVersions({ editing, settle, toaster, asked }: NewVersionsArgs, ready: boolean): void {
  const { sync } = useServices();
  useEffect(() => {
    if (!ready) return undefined;
    const { hold, latest, revision, savedRevision, alive } = editing;
    const look = async () => {
      const at = hold.current;
      const got = await at.look(() => ({ text: latest.current, written: revision.current > savedRevision.current }));
      if (!alive.current || hold.current !== at) return;
      if (got) {
        latest.current = got.text;
        savedRevision.current = revision.current;
        settle(got.text, "clean");
        toaster.show(got.said);
      } else asked();
    };
    // What can't be loaded now is found at Publish.
    const run = () => void look().catch(() => undefined);
    run();
    return sync.onChange((e) => {
      if (addsVersion(e, hold.current.canvas)) run();
    });
  }, [ready, editing, settle, toaster, asked, sync]);
}

/** A canvas draft, autosaved; saves run one at a time and flush on leaving, so navigating away never drops work. */
export function useDraft(artifactId?: string, startDraft?: string) {
  const services = useServices();
  const { client, sync, toaster } = services;
  const [content, setContent] = useState<DraftText>({ title: "", body: "", files: [] });
  const [status, setStatus] = useState<DraftStatus>("loading");
  const [error, setError] = useState<unknown>(null);
  const [attempt, setAttempt] = useState(0);
  const [, setQuestions] = useState(0);
  const asked = useCallback(() => setQuestions((n) => n + 1), []);
  const [first] = useState(() => new DraftHold(client, artifactId));
  const pending: Pending = useRef(undefined);
  const [owner] = useState(() => draftOwner(services.source?.id));
  const [slot] = useState(newSlot);
  const hold = useRef(first);
  const latest = useRef(content);
  const refs = {
    owner,
    slot: useRef(slot),
    shelve: () => {
      const key = draftKey(hold.current.id, artifactId);
      shelveUnsaved(owner, refs.slot.current, key, { content: latest.current, hold: hold.current });
    },
    hold,
    latest,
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
  const reload = useCallback(() => {
    setError(null);
    setStatus("loading");
    setAttempt((n) => n + 1);
  }, []);
  useNewVersions({ editing, settle, toaster, asked }, status !== "loading" && status !== "load-error");
  const { onKept, ...saver } = useDraftSaver({ sync, artifactId, editing, pending, settle, setStatus, setError, setContent, toaster, asked });
  useStartingDraft({ client, artifactId, startDraft, attempt, editing, settle, onKept });
  const { canvas, question } = editing.hold.current;
  return { content, status, error, reload, ...saver, canvas, question, hasDraft: () => !!editing.hold.current.id };
}
