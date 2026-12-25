import { useLayoutEffect } from "react";

/**
 * Keeps the rest of the click that opened something away from it: the second click of a double click lands on what
 * just appeared under the pointer, where it would close it or press a button nobody has read. A new click, a key and
 * a screen reader's press (`detail` 0) go through.
 */
export function useOpeningClick(open = true): void {
  useLayoutEffect(() => {
    if (!open) return;
    let fresh = false;
    const onMouse = (e: MouseEvent) => {
      if (e.detail <= 1) fresh ||= e.type === "mousedown";
      else if (!fresh) {
        e.preventDefault();
        e.stopImmediatePropagation();
      }
    };
    // On the window, before anything on the page hears it.
    window.addEventListener("mousedown", onMouse, true);
    window.addEventListener("click", onMouse, true);
    return () => {
      window.removeEventListener("mousedown", onMouse, true);
      window.removeEventListener("click", onMouse, true);
    };
  }, [open]);
}
