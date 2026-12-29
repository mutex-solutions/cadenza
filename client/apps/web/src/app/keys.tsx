import { composing } from "@cadenza/ui-web";
import { createContext, useContext, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { KeyId } from "@cadenza/keys";
import type { KeyHandlers } from "./keyHandlers.ts";
import { singleKeysPref } from "./prefs.ts";
import { byItself, untilLoaded } from "./staleChunks.ts";

/** How long a key pressed before the key list has loaded still counts. */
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

function makeRegistry(): Registry & { dispatch(ids: readonly KeyId[], e: KeyboardEvent): boolean } {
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
  return {
    add(h, base) {
      const entry = { h, base };
      stack = base ? [...stack, entry] : [entry, ...stack];
      return () => {
        stack = stack.filter((x) => x !== entry);
      };
    },
    dispatch,
    run: (id) => dispatch([id], new KeyboardEvent("keydown")),
    has: (id) => stack.some(({ h }) => !!h.current[id]),
  };
}

/**
 * One keydown listener for the whole app; the newest registration wins, so the screen in front gets the key first
 * and the app's own keys (go to, scroll, back) take what no screen wanted.
 */
export function KeyProvider({ children }: { children: ReactNode }) {
  const [registry] = useState(makeRegistry);

  // Layout effect, as for the handlers: a key pressed the moment the screen is on the page counts.
  useLayoutEffect(() => {
    let matcher = late?.createMatcher();
    // A key pressed before the key list has loaded runs as soon as it has.
    let early: KeyboardEvent[] = [];
    let loading = false;
    const part = byItself(true);
    const request = new AbortController();
    const load = () => {
      loading = true;
      const loaded = () => {
        matcher = late?.createMatcher();
        // It may have waited for the server: a key pressed long before must not run now.
        early.filter((e) => performance.now() - e.timeStamp < FRESH_MS).forEach(onKey);
      };
      // When it could not load, the next key asks again.
      const done = () => {
        early = [];
        loading = false;
      };
      void untilLoaded(loadKeys, part, request.signal).then(() => {
        loaded();
        done();
      }, done);
    };
    const onKey = (e: KeyboardEvent) => {
      if (!matcher) {
        early.push(e);
        if (!typingIn(e.target)) part.ask();
        if (!loading) load();
        return;
      }
      if (e.defaultPrevented || composing(e) || insidePopup(e.target) || choosing(e) || modalOpen()) {
        matcher.reset();
        return;
      }
      const { ids, taken } = matcher.press(e, { singleKeys: singleKeysPref.get(), typing: typingIn(e.target) }, e.timeStamp);
      if (taken || registry.dispatch(ids, e)) e.preventDefault();
    };
    if (!matcher) load();
    document.addEventListener("keydown", onKey);
    return () => {
      request.abort();
      document.removeEventListener("keydown", onKey);
    };
  }, [registry]);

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
