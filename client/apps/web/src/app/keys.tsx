import { createContext, useContext, useEffect, useLayoutEffect, useRef, type ReactNode } from "react";
import { actionsFor, type KeyId } from "@cadenza/keys";
import { singleKeysPref } from "./prefs.ts";

/** Runs an action; return false to let the next match (or the browser) have the key. */
type KeyHandler = (e: KeyboardEvent) => boolean | void;
export type KeyHandlers = Partial<Record<KeyId, KeyHandler>>;

interface Registry {
  add(h: { current: KeyHandlers }): () => void;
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

/** One keydown listener for the whole app; the newest registration wins, so the screen in front gets the key first. */
export function KeyProvider({ children }: { children: ReactNode }) {
  const stack = useRef<{ current: KeyHandlers }[]>([]);
  const registry = useRef<Registry>({
    add(h) {
      stack.current.push(h);
      return () => {
        stack.current = stack.current.filter((x) => x !== h);
      };
    },
  });

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing || insidePopup(e.target) || modalOpen()) return;
      const ids = actionsFor(e, { singleKeys: singleKeysPref.get(), typing: typingIn(e.target) });
      for (const id of ids) {
        for (let i = stack.current.length - 1; i >= 0; i--) {
          const run = stack.current[i]?.current[id];
          if (run && run(e) !== false) {
            e.preventDefault();
            return;
          }
        }
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  return <Ctx.Provider value={registry.current}>{children}</Ctx.Provider>;
}

/** Handles keys from the key list while the component is shown. */
export function useKeys(handlers: KeyHandlers): void {
  const reg = useContext(Ctx);
  const ref = useRef(handlers);
  ref.current = handlers;
  // Layout effect: the handler is ready as soon as the screen is on the page.
  useLayoutEffect(() => reg?.add(ref), [reg]);
}
