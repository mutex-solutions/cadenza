/**
 * The second click of a double click lands on whatever the first one put under the pointer. It must not close what just
 * opened, nor press a button nobody has read: the answer to a question that took its button's place, or the next row,
 * moved up. So it reaches no button or link but the one the first click pressed, and nothing at all once a dialog or
 * menu opened. A new click, a key and a screen reader's press (`detail` 0) go through.
 */
import { useLayoutEffect } from "react";

/** The button or link the last new press went to. */
let pressed: Element | null = null;
/** A dialog or menu opened since that press. */
let opened = false;
/** The last thing pressed was a key. */
let key = false;

/** Whether what opens now was opened with a key, not with a mouse or a finger. */
export const openedByKey = (): boolean => key;

function onMouse(e: MouseEvent) {
  const on = e.target instanceof Element ? e.target.closest("button, a") : null;
  if (e.detail > 1) {
    if (!opened && (!on || on === pressed)) return;
    e.preventDefault();
    e.stopImmediatePropagation();
  } else if (e.type === "mousedown") {
    pressed = on;
    opened = false;
  }
}

if (typeof window !== "undefined") {
  // On the window, before anything on the page hears it.
  window.addEventListener("mousedown", onMouse, true);
  window.addEventListener("click", onMouse, true);
  window.addEventListener("keydown", () => (key = true), true);
  window.addEventListener("pointerdown", () => (key = false), true);
}

/**
 * For what opens over the page, and for a button that becomes another one: every click waits for a new press, also one
 * beside it or on the button pressed.
 */
export function useOpeningClick(open = true): void {
  useLayoutEffect(() => {
    if (open) opened = true;
  }, [open]);
}
