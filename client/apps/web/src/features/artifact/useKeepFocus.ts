import { useEffect, type RefObject } from "react";

/**
 * Keeps focus on the page when what had it goes away (a card after its answer, a button after its action): the
 * title takes it, so the next key still has a place to start from.
 */
export function useKeepFocus(root: RefObject<HTMLElement | null>, title: RefObject<HTMLElement | null>, on: boolean): void {
  useEffect(() => {
    const el = root.current;
    if (!on || !el) return;
    let last: Element | null = null;
    let keyboard = false;
    const input = (event: Event) => {
      keyboard = event.type === "keydown";
    };
    const remember = (e: FocusEvent) => {
      last = e.target instanceof Element ? e.target : null;
    };
    const seen = new MutationObserver(() => {
      const at = document.activeElement;
      if (!last || last.isConnected || (at && at !== document.body)) return;
      last = null;
      if (document.querySelector("[role='dialog']")) return;
      title.current?.focus({ preventScroll: true });
      if (keyboard) title.current?.scrollIntoView({ block: "center" });
    });
    el.addEventListener("focusin", remember);
    el.addEventListener("keydown", input, true);
    el.addEventListener("pointerdown", input, true);
    seen.observe(el, { childList: true, subtree: true });
    return () => {
      el.removeEventListener("focusin", remember);
      el.removeEventListener("keydown", input, true);
      el.removeEventListener("pointerdown", input, true);
      seen.disconnect();
    };
  }, [root, title, on]);
}
