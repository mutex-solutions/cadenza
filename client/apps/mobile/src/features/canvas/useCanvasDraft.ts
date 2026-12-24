import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
import { AccessibilityInfo, AppState, Platform } from "react-native";
import {
  DraftConflict,
  DRAFT_REQUEST_WAIT_MS,
  DraftHold,
  draftKey,
  DraftMoved,
  onceSeen,
  type DraftChoice,
  type DraftText,
  type InFront,
} from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { randomBytes } from "../../native/randomBytes";
import { unsavedCanvases } from "./unsavedCanvases";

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
  kept: boolean,
  onLoad: (got: { text: DraftText; version?: number }) => void,
  onError: (text: string) => void,
) {
  useEffect(() => {
    if (kept) return undefined;
    let live = true;
    hold.open(draftId).then(
      (got) => live && onLoad(got),
      (e: unknown) => live && onError(errorText(e)),
    );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- onLoad and onError write refs and setters: load again only for another canvas
  }, [hold, draftId, kept]);
}

/** What the last save, publish or discard came to. */
function useOutcome(dirty: MutableRefObject<boolean>) {
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState(false);
  /** Why the last Publish didn't go through: it stays until the next one or until the draft is discarded. */
  const [stopped, setStopped] = useState<unknown>();

  const failed = useCallback(
    (e: unknown, message = errorText(e)) => {
      const both = e instanceof DraftConflict;
      // Also after publishing or discarding: until the person has chosen, this text is nowhere else.
      if (both) dirty.current = true;
      setConflict(both);
      setError(both ? "" : message);
    },
    [dirty],
  );

  const succeeded = useCallback((isSaved: boolean) => {
    setSaved(isSaved);
    setConflict(false);
    setError("");
  }, []);

  return { saved, error, setError, conflict, stopped, setStopped, failed, succeeded };
}

const app: InFront = {
  // Not known before the first event on some platforms: then it has just been opened.
  now: () => !AppState.currentState || AppState.currentState === "active",
  onChange: (f) => {
    const sub = AppState.addEventListener("change", f);
    return () => sub.remove();
  },
};

/** Once the person sees why Publish stopped, the draft keeps that, for when it is opened again. */
function useTold(stopped: unknown, hold: DraftHold, dirty: MutableRefObject<boolean>, save: () => Promise<void>): void {
  // An effect: it runs once the message is on the screen, and never in an editor that was left.
  useEffect(() => {
    if (!stopped) return undefined;
    return onceSeen(app, () => {
      // Android reads it out itself (Note). Queued: VoiceOver may still be saying the button.
      if (Platform.OS === "ios") AccessibilityInfo.announceForAccessibilityWithOptions(errorText(stopped), { queue: true });
      if (!(stopped instanceof DraftMoved) || !hold.told()) return;
      dirty.current = true;
      void save().catch(() => undefined);
    });
  }, [stopped, hold, dirty, save]);
}

/** The text on the screen, and saving it after each pause, one save at a time. */
function useSaving(hold: DraftHold, owner: object) {
  const [content, setContent] = useState<DraftText>(EMPTY);
  /** Counts the texts put on the screen from outside; 0 until the draft is here. */
  const [shown, setShown] = useState(0);
  const latest = useRef(content);
  /** Typed since the last save that arrived. */
  const dirty = useRef(false);
  const { succeeded, ...outcome } = useOutcome(dirty);
  const { failed } = outcome;
  /** Until the draft is here, typing would be saved over it. */
  const loaded = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const discarding = useRef(false);

  /** Puts a text on the screen that needs no saving. */
  const show = useCallback(
    (text: DraftText, isSaved: boolean) => {
      loaded.current = true;
      dirty.current = false;
      latest.current = text;
      setContent(text);
      setShown((n) => n + 1);
      succeeded(isSaved);
    },
    [succeeded],
  );

  const save = useCallback((): Promise<void> => {
    clearTimeout(timer.current);
    const next = chain.current.then(async () => {
      if (!loaded.current || discarding.current) return;
      const text = latest.current;
      // Sent now, it would land in the account of whoever signed in since.
      if (!unsavedCanvases.isHere(owner)) throw new Error("Someone else is signed in now");
      await hold.save(text, () => !discarding.current);
      if (discarding.current && !hold.has(text)) return;
      if (latest.current === text) dirty.current = false;
      succeeded(true);
    });
    chain.current = next.catch(failed);
    return next;
  }, [hold, owner, failed, succeeded]);

  useTold(outcome.stopped, hold, dirty, save);

  const change = useCallback(
    (patch: Partial<DraftText>) => {
      if (!loaded.current || discarding.current) return;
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
    if (loaded.current && dirty.current && !discarding.current) await save();
  }, [save]);

  /** Drops the save that is due and waits for the one on its way. */
  const settled = useCallback(async () => {
    clearTimeout(timer.current);
    await chain.current;
  }, []);

  return { ...outcome, content, shown, latest, dirty, loaded, show, save, change, flush, settled, discarding };
}

async function discardBeforeDeadline(hold: DraftHold, ctl: AbortController): Promise<void> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const deadline = new Promise<never>((_, reject) => {
    timer = setTimeout(() => {
      reject(new Error(S.canvas.discardTimedOut));
      ctl.abort();
    }, DRAFT_REQUEST_WAIT_MS);
  });
  try {
    await Promise.race([hold.discard(ctl.signal), deadline]);
  } finally {
    clearTimeout(timer);
  }
}

function useDiscarding(hold: DraftHold, saving: ReturnType<typeof useSaving>, open: MutableRefObject<boolean>) {
  const { discarding, settled, show, setStopped, loaded, dirty, failed } = saving;
  async function discard() {
    if (discarding.current) return undefined;
    const ctl = hold.canvas ? new AbortController() : undefined;
    // Let an active write settle before deleting, but don't start any more saves.
    discarding.current = true;
    try {
      await settled();
      if (ctl) await discardBeforeDeadline(hold, ctl);
      else await hold.discard();
      if (!open.current) return undefined;
      show(EMPTY, false);
      setStopped(undefined);
      if (hold.canvas) loaded.current = false;
      return hold.canvas;
    } catch (e) {
      if (!open.current) return undefined;
      const refused = e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408;
      if (ctl && !refused) dirty.current = true;
      const outcome = refused ? S.canvas.discardRefused : S.canvas.discardUnconfirmed;
      failed(e, ctl?.signal.aborted ? S.canvas.discardTimedOut : `${outcome} ${errorText(e)}`);
      return undefined;
    } finally {
      discarding.current = false;
    }
  }

  function leaveDuringDiscard() {
    if (!discarding.current) return false;
    open.current = false;
    loaded.current = false;
    return true;
  }
  return { discard, leaveDuringDiscard };
}

/** Saves when the app goes to the background and when the editor closes; text that can't be saved then is kept. */
function useSaveOnLeaving(flush: () => Promise<void>, keep: (e: unknown) => void) {
  const open = useRef(false);
  const now = useRef({ flush, keep });
  now.current = { flush, keep };
  useEffect(() => {
    open.current = true;
    const sub = AppState.addEventListener("change", (state) => {
      if (state !== "active") void now.current.flush().catch(() => undefined);
    });
    return () => {
      open.current = false;
      sub.remove();
      void now.current.flush().catch((e: unknown) => now.current.keep(e));
    };
  }, []);
  return open;
}

/** Once confirm agrees, saves what is left and publishes it as the canvas's next version; returns the artifact's id. */
function usePublishing(hold: DraftHold, saving: ReturnType<typeof useSaving>) {
  const { latest, dirty, change, save, failed, setError, setStopped } = saving;
  return useCallback(
    async (confirm: () => Promise<void> | undefined): Promise<string> => {
      setStopped(undefined);
      try {
        await confirm();
        if (!latest.current.title.trim()) change({ title: "Untitled canvas" });
        await save();
        const out = await hold.publish(latest.current).catch((e: unknown) => {
          // The draft was gone, and saving the text again failed.
          if (!hold.has(latest.current)) dirty.current = true;
          throw e;
        });
        return out.artifact_id;
      } catch (e) {
        if (e instanceof DraftConflict) failed(e);
        else {
          setError(""); // a failed save put it under the text too
          setStopped(e);
        }
        throw e;
      }
    },
    [change, save, hold, latest, dirty, failed, setError, setStopped],
  );
}

/**
 * A canvas's private draft on the server: saved after each pause, then published or discarded. onKept hears when the
 * editor closed with text that could not be saved; opening the canvas again shows it.
 */
export function useCanvasDraft(start: { artifactId?: string; draftId?: string }, onKept: () => void) {
  const { client, sourceId } = useApp();
  const [owner] = useState(() => unsavedCanvases.owner(sourceId));
  const [kept] = useState(() => unsavedCanvases.take(owner, draftKey(start.draftId, start.artifactId)));
  const [hold] = useState(() => kept?.hold ?? new DraftHold(client, start.artifactId, randomBytes));
  const [published, setPublished] = useState(0);
  const saving = useSaving(hold, owner);
  const { content, shown, latest, saved, error, setError, conflict, stopped } = saving;
  const { show, dirty, failed, save, change, flush, settled } = saving;

  // Where it starts (as on the web): the draft asked for, your draft of this canvas, its published version, or empty.
  useStartContent(
    hold,
    start.draftId,
    !!kept,
    (got) => {
      show(got.text, !!hold.id);
      setPublished(got.version ?? 0);
    },
    setError,
  );
  useEffect(() => {
    if (!kept) return;
    show(kept.content, false);
    dirty.current = true;
    failed(kept.error);
  }, [kept, show, dirty, failed]);

  const open = useSaveOnLeaving(flush, (e) => {
    const key = draftKey(hold.id, start.artifactId);
    if (unsavedCanvases.keep(owner, key, { content: latest.current, error: e, hold })) onKept();
  });

  const publish = usePublishing(hold, saving);
  const discard = useDiscarding(hold, saving, open);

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
  return {
    content,
    shown,
    change,
    publish,
    flush,
    ...discard,
    choose,
    saved,
    error,
    setError,
    conflict,
    stopped: stopped ? errorText(stopped) : "",
    canvas: hold.canvas,
    empty,
    published,
  };
}
