import { useCallback, useEffect, useRef, useState, type MutableRefObject } from "react";
import { AccessibilityInfo, AppState, Platform } from "react-native";
import {
  addsVersion,
  DraftConflict,
  DRAFT_REQUEST_WAIT_MS,
  DraftHold,
  draftKey,
  DraftMoved,
  onceSeen,
  openDraft,
  SaveAgain,
  type DraftChoice,
  type DraftText,
  type InFront,
} from "@cadenza/app-state";
import { ApiError, type SyncEngine } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { randomBytes } from "../../native/randomBytes";
import { unsavedCanvases } from "./unsavedCanvases";
import { useDraftRow } from "./useDraftRow";
import { useMoving } from "./useMoving";

const EMPTY: DraftText = { title: "", body: "", files: [] };

/**
 * How long typing pauses before the draft saves.
 * @internal Exported for its tests.
 */
export const SAVE_AFTER_MS = 800;
/** Text not saved for this long is put on the phone too, in case the app closes. */
const SHELVE_AFTER_MS = 2000;

/** Loads the start once per canvas, trying again while there is no connection, and hands it (or the error) over. */
function useStartContent(
  hold: DraftHold,
  draftId: string | undefined,
  kept: boolean,
  onLoad: (got: { text: DraftText; version?: number }) => void,
  onError: (text: string) => void,
) {
  useEffect(() => {
    if (kept) return undefined;
    return openDraft(hold, draftId, onLoad, (e) => onError(errorText(e)));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- onLoad and onError write refs and setters: load again only for another canvas
  }, [hold, draftId, kept]);
}

/** What the last save, publish or discard came to. */
function useOutcome(hold: DraftHold, latest: MutableRefObject<DraftText>, dirty: MutableRefObject<boolean>) {
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState("");
  const [, setQuestions] = useState(0);
  /** Why the last Publish didn't go through: it stays until the next one or until the draft is discarded. */
  const [stopped, setStopped] = useState<unknown>();

  /** The hold has a question now, or no more: draw it. */
  const asked = useCallback(() => setQuestions((n) => n + 1), []);

  const failed = useCallback(
    (e: unknown, message = errorText(e)) => {
      const both = e instanceof DraftConflict;
      // Also after publishing or discarding: until the person has chosen, this text may be nowhere else.
      if (both && !hold.has(latest.current)) dirty.current = true;
      asked();
      setError(both ? "" : message);
    },
    [hold, latest, dirty, asked],
  );

  const succeeded = useCallback(
    (isSaved: boolean) => {
      setSaved(isSaved);
      asked();
      setError("");
    },
    [asked],
  );

  return { saved, error, setError, stopped, setStopped, failed, succeeded, asked };
}

const app: InFront = {
  // Not known before the first event on some platforms: then it has just been opened.
  now: () => !AppState.currentState || AppState.currentState === "active",
  onChange: (f) => {
    const sub = AppState.addEventListener("change", f);
    return () => sub.remove();
  },
};

/** The person sees why Publish stopped, or what they have to choose. */
function useTold(stopped: unknown, hold: DraftHold): void {
  const { question } = hold;
  useEffect(() => {
    if (question && Platform.OS === "ios") AccessibilityInfo.announceForAccessibilityWithOptions(question, { queue: true });
  }, [question]);
  // An effect: it runs once the message is on the screen, and never in an editor that was left.
  useEffect(() => {
    if (!stopped) return undefined;
    return onceSeen(app, () => {
      // Android reads it out itself (Note). Queued: VoiceOver may still be saying the button.
      if (Platform.OS === "ios") AccessibilityInfo.announceForAccessibilityWithOptions(errorText(stopped), { queue: true });
      if (stopped instanceof DraftMoved) hold.told();
    });
  }, [stopped, hold]);
}

type Owner = ReturnType<typeof unsavedCanvases.owner>;

/** Where the phone keeps an editor's text while it is not saved. */
interface Place {
  owner: Owner;
  slot: string;
  artifactId?: string;
  sync: Pick<SyncEngine, "getState" | "subscribe">;
}

/** Saves once more when the connection is back, or after a pause, while the editor is open. */
function useSaveAgain(sync: Place["sync"], save: () => Promise<void>) {
  const again = useRef<SaveAgain | undefined>(undefined);
  const now = useRef(save);
  now.current = save;
  useEffect(() => {
    const saver = new SaveAgain(sync, () => void now.current().catch(() => undefined));
    again.current = saver;
    return () => {
      saver.stop();
      again.current = undefined;
    };
  }, [sync]);
  return again;
}

interface Typed {
  latest: MutableRefObject<DraftText>;
  dirty: MutableRefObject<boolean>;
  loaded: MutableRefObject<boolean>;
  discarding: MutableRefObject<boolean>;
}

/** Keeps what is not saved on the phone, and lets go of it. */
function useShelf(hold: DraftHold, { owner, slot, artifactId }: Place, { latest, dirty, loaded, discarding }: Typed) {
  const due = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(due.current), []);
  const shelve = useCallback(() => {
    clearTimeout(due.current);
    due.current = undefined;
    if (!loaded.current || !dirty.current || discarding.current) return;
    unsavedCanvases.shelve(owner, slot, draftKey(hold.id, artifactId), { content: latest.current, hold });
  }, [hold, owner, slot, artifactId, latest, dirty, loaded, discarding]);
  const shelveSoon = useCallback(() => {
    due.current ??= setTimeout(shelve, SHELVE_AFTER_MS);
  }, [shelve]);
  /** The text is saved, or not wanted any more. */
  const done = useCallback(() => unsavedCanvases.done(owner, slot), [owner, slot]);
  return { shelve, shelveSoon, done };
}

/** The text on the screen, and saving it after each pause, one save at a time. */
type Timer = MutableRefObject<ReturnType<typeof setTimeout> | undefined>;

/** Drops the save that is due and waits for the one on its way. */
function useSettled(timer: Timer, chain: MutableRefObject<Promise<unknown>>): () => Promise<void> {
  return useCallback(async () => {
    clearTimeout(timer.current);
    await chain.current;
  }, [timer, chain]);
}

function useSaving(hold: DraftHold, place: Place) {
  const { owner, sync } = place;
  const [content, setContent] = useState<DraftText>(EMPTY);
  /** Counts the texts put on the screen from outside; 0 until the draft is here. */
  const [shown, setShown] = useState(0);
  const latest = useRef(content);
  /** Typed since the last save that arrived. */
  const dirty = useRef(false);
  const { succeeded, ...outcome } = useOutcome(hold, latest, dirty);
  const { failed } = outcome;
  /** Until the draft is here, typing would be saved over it. */
  const loaded = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const discarding = useRef(false);
  const again = useSaveAgain(sync, () => flush());
  const { shelve, shelveSoon, done } = useShelf(hold, place, { latest, dirty, loaded, discarding });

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
      // Sent now, it would land in the account of whoever signed in since.
      if (!unsavedCanvases.isHere(owner)) throw new Error("Someone else is signed in now");
      const text = await hold.saveEditor(latest, setContent);
      if (latest.current === text) {
        dirty.current = false;
        done();
      }
      again.current?.saved();
      succeeded(true);
    });
    chain.current = next.catch((e: unknown) => {
      failed(e);
      shelve();
      again.current?.failed(e);
    });
    return next;
  }, [hold, owner, failed, succeeded, done, shelve, again]);

  useTold(outcome.stopped, hold);

  const change = useCallback(
    (patch: Partial<DraftText>) => {
      if (!loaded.current || discarding.current) return;
      latest.current = { ...latest.current, ...patch };
      dirty.current = true;
      setContent(latest.current);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => void save().catch(() => undefined), SAVE_AFTER_MS);
      shelveSoon();
    },
    [save, shelveSoon],
  );

  /** Saves what is not saved yet (Cancel and going back keep the draft). */
  const flush = useCallback(async () => {
    clearTimeout(timer.current);
    if (loaded.current && dirty.current && !discarding.current) await save();
  }, [save]);

  const settled = useSettled(timer, chain);

  return { ...outcome, content, shown, latest, dirty, loaded, chain, show, save, change, flush, settled, discarding, shelve, done };
}

type Kept = ReturnType<typeof unsavedCanvases.take>;

/** Text kept from before is shown and saved at once, after the save of it that may be on its way. */
function useKeptText(hold: DraftHold, kept: Kept, saving: ReturnType<typeof useSaving>): void {
  const { show, dirty, failed, chain, save } = saving;
  useEffect(() => {
    if (!kept) return;
    show(kept.content, false);
    dirty.current = true;
    if (hold.blocked) return failed(new DraftConflict());
    if (kept.saving) chain.current = kept.saving;
    void save().catch(() => undefined);
  }, [hold, kept, show, dirty, failed, chain, save]);
}

function useDiscarding(hold: DraftHold, saving: ReturnType<typeof useSaving>, open: MutableRefObject<boolean>, onGone: () => void) {
  const { discarding, settled, show, setStopped, loaded, dirty, failed, shelve, done } = saving;
  async function discard() {
    if (discarding.current) return undefined;
    const ctl = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    // Let an active write settle before deleting, but don't start any more saves.
    discarding.current = true;
    try {
      await settled();
      // Also when the answer gets lost: it must not come back by itself.
      done();
      timer = setTimeout(() => ctl.abort(), DRAFT_REQUEST_WAIT_MS);
      await hold.discard(ctl.signal);
      onGone();
      if (!open.current) return undefined;
      show(EMPTY, false);
      setStopped(undefined);
      if (hold.canvas) loaded.current = false;
      return hold.canvas;
    } catch (e) {
      if (!open.current) return undefined;
      const refused = e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408;
      if (!refused || ctl.signal.aborted) dirty.current = true;
      const outcome = refused ? S.canvas.discardRefused : S.canvas.discardUnconfirmed;
      failed(e, ctl.signal.aborted ? S.canvas.discardTimedOut : `${outcome} ${errorText(e)}`);
      return undefined;
    } finally {
      clearTimeout(timer);
      discarding.current = false;
      if (open.current) shelve();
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
function useSaveOnLeaving(flush: () => Promise<void>, shelve: () => void, keep: (e: unknown) => void) {
  const open = useRef(false);
  const now = useRef({ flush, shelve, keep });
  now.current = { flush, shelve, keep };
  useEffect(() => {
    open.current = true;
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") return;
      now.current.shelve();
      void now.current.flush().catch(() => undefined);
    });
    return () => {
      open.current = false;
      sub.remove();
      // The save may never be answered: until it is, the text is on the phone.
      now.current.shelve();
      void now.current.flush().catch((e: unknown) => now.current.keep(e));
    };
  }, []);
  return open;
}

/** The published version the text began with; 0 when there is none, or when another version or draft came since. */
function usePublished(hold: DraftHold) {
  const [published, setPublished] = useState(0);
  const { question } = hold;
  useEffect(() => {
    if (question) setPublished(0);
  }, [question]);
  return [published, setPublished] as const;
}

/**
 * Hears of a version added while the editor is open, or since the draft in it was begun: a text nobody wrote on yet is
 * replaced by the new one, and onShown says so; written text becomes a question. Publish looks again by itself.
 */
function useNewVersions(hold: DraftHold, saving: ReturnType<typeof useSaving>, onShown: (said: string) => void): void {
  const { sync } = useApp();
  const { shown, latest, dirty, show, asked, discarding } = saving;
  const say = useRef(onShown);
  say.current = onShown;
  const ready = shown > 0;
  useEffect(() => {
    if (!ready) return undefined;
    let live = true;
    const look = async () => {
      const got = await hold.look(() => ({ text: latest.current, written: dirty.current || discarding.current }));
      if (!live) return;
      if (!got) return asked();
      show(got.text, false);
      say.current(got.said);
    };
    // What can't be loaded now is found at Publish.
    const run = () => void look().catch(() => undefined);
    run();
    const stop = sync.onChange((e) => {
      if (addsVersion(e, hold.canvas)) run();
    });
    return () => {
      live = false;
      stop();
    };
  }, [ready, hold, sync, latest, dirty, discarding, show, asked]);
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
        const out = await hold.publish(latest.current, save).catch((e: unknown) => {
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

/** Settles which text to go on with: the draft was changed in two places, or there is a newer version. */
function useChoosing(hold: DraftHold, saving: ReturnType<typeof useSaving>) {
  const { latest, show, dirty, discarding, failed, save, change, settled, done } = saving;
  return useCallback(
    async (choice: DraftChoice) => {
      // Nothing is added to a text that is being thrown away, not even a file whose upload ends now.
      discarding.current = choice === "theirs";
      let text: DraftText;
      try {
        await settled();
        text = await hold.settle(choice, latest.current);
      } catch (e) {
        failed(e);
        throw e;
      } finally {
        discarding.current = false;
      }
      if (choice === "mine" && text !== latest.current) change({ title: text.title });
      if (choice === "theirs") {
        done();
        return show(text, !!hold.id);
      }
      // Until it is saved, only this editor knows the choice.
      dirty.current = true;
      return save();
    },
    [change, hold, latest, dirty, discarding, failed, save, settled, show, done],
  );
}

/**
 * A canvas's private draft on the server: saved after each pause, then published or discarded. onKept hears when the
 * editor closed with text that could not be saved; opening the canvas again shows it. onShown hears that a newer
 * version took the place of a text nobody wrote on.
 */
export function useCanvasDraft(
  start: { artifactId?: string; draftId?: string },
  { onKept, onShown }: { onKept: (e: unknown) => void; onShown: (said: string) => void },
) {
  const { client, sourceId, sync } = useApp();
  const [owner] = useState(() => unsavedCanvases.owner(sourceId));
  const [kept] = useState(() => unsavedCanvases.take(owner, draftKey(start.draftId, start.artifactId), client));
  const [slot] = useState(() => kept?.slot ?? unsavedCanvases.slot());
  const [hold] = useState(() => kept?.hold ?? new DraftHold(client, start.artifactId, randomBytes));
  const [published, setPublished] = usePublished(hold);
  const saving = useSaving(hold, { owner, slot, artifactId: start.artifactId, sync });
  const { content, shown, latest, saved, error, setError, stopped } = saving;
  const { show, change, flush, shelve } = saving;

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
  useKeptText(hold, kept, saving);

  useNewVersions(hold, saving, (said) => {
    setPublished(0);
    onShown(said);
  });

  const open = useSaveOnLeaving(flush, shelve, (e) => {
    const key = draftKey(hold.id, start.artifactId);
    if (unsavedCanvases.keep(owner, key, { content: latest.current, error: e, hold }, slot)) onKept(e);
  });

  const row = useDraftRow(start.draftId);
  const publish = row.published(usePublishing(hold, saving));
  const discard = useDiscarding(hold, saving, open, row.drop);
  const move = row.moved(useMoving(hold, owner, saving));
  const choose = useChoosing(hold, saving);
  const empty = !content.title.trim() && !content.body.trim() && content.files.length === 0;
  return {
    content,
    shown,
    change,
    publish,
    flush,
    ...discard,
    move,
    choose,
    saved,
    error,
    setError,
    question: hold.question,
    stopped: stopped ? errorText(stopped) : "",
    canvas: hold.canvas,
    empty,
    published,
  };
}
