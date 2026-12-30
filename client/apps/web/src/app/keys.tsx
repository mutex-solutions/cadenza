import { composing } from "@cadenza/ui-web";
import { createContext, useContext, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { flushSync } from "react-dom";
import type { KeyId } from "@cadenza/keys";
import type { KeyHandlers } from "./keyHandlers.ts";
import { singleKeysPref } from "./prefs.ts";
import { movesMade } from "./router.tsx";
import { byItself, untilLoaded } from "./staleChunks.ts";

/** How long a key pressed before anything could take it still counts. */
const FRESH_MS = 3000;

type Late = typeof import("./lateKeys.ts");
let late: Late | undefined;

/**
 * Loads the key list and what runs with it. They come right after the first screen: showing it needs neither.
 *
 * @internal Exported for the tests.
 */
export function loadKeys(): Promise<void> {
  return import("./lateKeys.ts").then((m) => {
    late = m;
  });
}

/** @internal For its tests: as before the key list has loaded. */
export function forgetKeys(): void {
  late = undefined;
}

export type { KeyHandlers };

/** Runs actions by name, for the command bar. */
export interface KeyRunner {
  /** Runs an action as its key would; false when nothing on screen takes it. */
  run(id: KeyId): boolean;
  /** True when something on screen handles the action. */
  has(id: KeyId): boolean;
}

interface Registry extends KeyRunner {
  add(h: { readonly current: KeyHandlers }, base: boolean): () => void;
  /** Keeps the keys of these actions that nothing takes, until the function it returns is called: then they run. */
  hold(ids: readonly KeyId[]): () => void;
}

const Ctx = createContext<Registry | null>(null);

function typingIn(t: EventTarget | null): boolean {
  if (!(t instanceof HTMLElement)) return false;
  return (
    t.isContentEditable ||
    t instanceof HTMLTextAreaElement ||
    t instanceof HTMLSelectElement ||
    (t instanceof HTMLInputElement && !["checkbox", "radio", "button"].includes(t.type))
  );
}

/** Arrows in a group of native radio buttons choose the next one. */
function choosing(e: KeyboardEvent): boolean {
  return e.key.startsWith("Arrow") && e.target instanceof HTMLInputElement && e.target.type === "radio";
}

/** Menus and dialogs (including native ones) handle their own keys; the app's shortcuts wait until they close. */
function insidePopup(t: EventTarget | null): boolean {
  return t instanceof Element && !!t.closest('[role="dialog"], [role="menu"], dialog[open]');
}

/** A modal dialog is open: the page under it takes no keys, even when focus has fallen back to <body>. */
function modalOpen(): boolean {
  return !!document.querySelector('[role="dialog"][aria-modal="true"]');
}

/** A key pressed before anything could take it, the screen it was pressed on, and what it asks for once that is known. */
interface Kept {
  e: KeyboardEvent;
  move: number;
  ids: readonly KeyId[];
}

const keep = (e: KeyboardEvent, ids: readonly KeyId[] = []): Kept => ({ e, move: movesMade(), ids });

/**
 * Runs keys pressed earlier, each once what the one before it did shows. One pressed long ago or on another screen
 * doesn't run, nor one after which somebody began to type or opened something.
 */
function runKept(kept: Kept[], run: (key: Kept) => void): void {
  for (const key of kept) {
    const at = document.activeElement;
    if (key.move !== movesMade() || performance.now() - key.e.timeStamp >= FRESH_MS) continue;
    if (modalOpen() || (at !== key.e.target && (typingIn(at) || insidePopup(at)))) continue;
    flushSync(() => run(key));
  }
}

/** The browser's own search has this key too: it must not open while the app's can't yet. */
const isSearchKey = (e: KeyboardEvent) => (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "k";

function makeRegistry(): Registry & { press(ids: readonly KeyId[], e: KeyboardEvent): boolean } {
  // Newest first; the app's own keys (base) come after every screen's.
  let stack: { h: { readonly current: KeyHandlers }; base: boolean }[] = [];
  const dispatch = (ids: readonly KeyId[], e: KeyboardEvent): boolean => {
    for (const id of ids) {
      for (const { h } of stack) {
        const run = h.current[id];
        if (run && run(e) !== false) return true;
      }
    }
    return false;
  };
  const awaited = new Set<{ ids: readonly KeyId[]; kept: Kept[] }>();
  return {
    hold(ids) {
      const wait = { ids, kept: [] as Kept[] };
      awaited.add(wait);
      return () => {
        awaited.delete(wait);
        // Once the screen that has its answer is on the page, with its handlers.
        queueMicrotask(() => runKept(wait.kept, (key) => dispatch(key.ids, key.e)));
      };
    },
    add(h, base) {
      const entry = { h, base };
      stack = base ? [...stack, entry] : [entry, ...stack];
      return () => {
        stack = stack.filter((x) => x !== entry);
      };
    },
    press(ids, e) {
      if (dispatch(ids, e)) return true;
      const wait = [...awaited].find((w) => ids.some((id) => w.ids.includes(id)));
      wait?.kept.push(keep(e, ids));
      return !!wait;
    },
    run: (id) => dispatch([id], new KeyboardEvent("keydown")),
    has: (id) => stack.some(({ h }) => !!h.current[id]),
  };
}

/**
 * One keydown listener for the whole app; the newest registration wins, so the screen in front gets the key first
 * and the app's own keys (go to, scroll, back) take what no screen wanted. Until the app is `ready` it only keeps the keys.
 */
export function KeyProvider({ ready = true, children }: { ready?: boolean; children: ReactNode }) {
  const [registry] = useState(makeRegistry);
  // Keys pressed before the key list has loaded run as soon as it has.
  const early = useRef<Kept[]>([]);

  // Layout effect, as for the handlers: a key pressed the moment the screen is on the page counts.
  useLayoutEffect(() => {
    let matcher = ready ? late?.createMatcher() : undefined;
    let loading = false;
    const part = byItself(true);
    const request = new AbortController();
    const load = () => {
      loading = true;
      const loaded = () => {
        matcher = late?.createMatcher();
        runKept(early.current.splice(0), ({ e }) => take(e, true));
      };
      // When it could not load, the next key asks again.
      const done = () => {
        if (request.signal.aborted) return;
        early.current = [];
        loading = false;
      };
      void untilLoaded(loadKeys, part, request.signal).then(() => {
        loaded();
        done();
      }, done);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return matcher?.reset();
      if (matcher) return take(e);
      if (!modalOpen()) early.current.push(keep(e));
      if (isSearchKey(e)) e.preventDefault();
      if (!ready) return;
      if (!typingIn(e.target)) part.ask();
      if (!loading) load();
    };
    const take = (e: KeyboardEvent, replay = false) => {
      if (!matcher) return;
      if (composing(e) || insidePopup(e.target) || choosing(e) || modalOpen()) return matcher.reset();
      const { ids, taken } = matcher.press(e, { singleKeys: singleKeysPref.get(), typing: typingIn(e.target) }, e.timeStamp);
      // A card may have appeared since the key was pressed. Only live keys can answer it.
      const actions = replay ? ids.filter((id) => id !== "approve" && id !== "deny" && id !== "queue") : ids;
      if (taken || registry.press(actions, e)) e.preventDefault();
    };
    if (early.current.length) part.ask();
    if (ready && (!matcher || early.current.length)) load();
    document.addEventListener("keydown", onKey);
    return () => {
      request.abort();
      document.removeEventListener("keydown", onKey);
    };
  }, [registry, ready]);

  return <Ctx.Provider value={registry}>{children}</Ctx.Provider>;
}

/** Handles keys from the key list while the component is shown. `base` handlers run after every screen's. */
export function useKeys(handlers: KeyHandlers, base = false): void {
  const reg = useContext(Ctx);
  const ref = useRef(handlers);
  ref.current = handlers;
  // Layout effect: the handler is ready as soon as the screen is on the page.
  useLayoutEffect(() => reg?.add(ref, base), [reg, base]);
}

/**
 * While a screen doesn't know yet whether it takes these keys, pass their actions: one pressed now runs when `ids` is
 * undefined again. Pass the same list each time.
 */
export function useAwaitedKeys(ids: readonly KeyId[] | undefined): void {
  const reg = useContext(Ctx);
  useLayoutEffect(() => (ids ? reg?.hold(ids) : undefined), [reg, ids]);
}

const NONE: KeyHandlers = {};

/**
 * Handles keys with what loads after the first screen: `make` gives the handlers when a key comes, and until that
 * has loaded there are none.
 */
export function useLateKeys(make: (late: Late) => KeyHandlers, base = false): void {
  const reg = useContext(Ctx);
  const ref = useRef(make);
  ref.current = make;
  useLayoutEffect(() => {
    const h = {
      get current() {
        return late ? ref.current(late) : NONE;
      },
    };
    return reg?.add(h, base);
  }, [reg, base]);
}

const NO_KEYS: KeyRunner = { run: () => false, has: () => false };

/** Runs actions by name where the keys work. */
export function useKeyRunner(): KeyRunner {
  return useContext(Ctx) ?? NO_KEYS;
}
