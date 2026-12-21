import { createContext, useContext, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { createMatcher, type KeyId } from "@cadenza/keys";
import { singleKeysPref } from "./prefs.ts";

/** Runs an action; return false to let the next match (or the browser) have the key. */
type KeyHandler = (e: KeyboardEvent) => boolean | void;
export type KeyHandlers = Partial<Record<KeyId, KeyHandler>>;

/** Runs actions by name, for the command bar. */
export interface KeyRunner {
  /** Runs an action as its key would; false when nothing on screen takes it. */
  run(id: KeyId): boolean;
  /** True when something on screen handles the action. */
  has(id: KeyId): boolean;
}

interface Registry extends KeyRunner {
  add(h: { current: KeyHandlers }, base: boolean): () => void;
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
  let stack: { h: { current: KeyHandlers }; base: boolean }[] = [];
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

  useEffect(() => {
    const matcher = createMatcher();
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing || insidePopup(e.target) || modalOpen()) {
        matcher.reset();
        return;
      }
      const { ids, taken } = matcher.press(e, { singleKeys: singleKeysPref.get(), typing: typingIn(e.target) }, e.timeStamp);
      if (taken || registry.dispatch(ids, e)) e.preventDefault();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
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

const NO_KEYS: KeyRunner = { run: () => false, has: () => false };

/** Runs actions by name where the keys work. */
export function useKeyRunner(): KeyRunner {
  return useContext(Ctx) ?? NO_KEYS;
}
