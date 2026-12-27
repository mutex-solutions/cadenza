// Keep page focus and refresh the same data after retry, save or undo.
import { errorLine } from "@cadenza/app-transport";
import { useCallback, useEffect, useMemo, type RefObject } from "react";
import { useServices } from "../../app/services.tsx";
import type { Notify } from "./notify.ts";
import { useKeepFocus } from "./useKeepFocus.ts";
import { useRetryWhenBack } from "./useRetryWhenBack.ts";

interface Page {
  heading: RefObject<HTMLHeadingElement | null>;
  column: RefObject<HTMLElement | null>;
  loaded: boolean;
  failed: boolean;
  refresh: () => void;
  reloadAccess: () => Promise<void>;
  askWhose: () => void;
  redraw: () => void;
}
export function useArtifactFeedback({ heading, column, loaded, failed, refresh, reloadAccess, askWhose, redraw }: Page) {
  const { toaster } = useServices();
  const show = useCallback((text: string, undo?: (keyboard?: boolean) => void, ms?: number) => toaster.show(text, undo, ms), [toaster]);
  // Arriving with nothing focused (j, k, a link, Back), the title takes focus so it never disappears; a row still
  // focused in the sidebar keeps it.
  useEffect(() => {
    if (loaded && (!document.activeElement || document.activeElement === document.body)) heading.current?.focus({ preventScroll: true });
  }, [loaded, heading]);
  useKeepFocus(column, heading, loaded);

  // Try again or back online: draw the body anew too, so its files are asked for again.
  const retry = useCallback(() => {
    refresh();
    void reloadAccess();
    askWhose();
    redraw();
  }, [refresh, reloadAccess, askWhose, redraw]);
  useRetryWhenBack(failed, retry);
  const notify: Notify = useMemo(() => {
    const changed = () => {
      refresh();
      void reloadAccess();
    };
    const undoThen = (undo: () => Promise<void>) => (keyboard?: boolean) => {
      const at = document.activeElement;
      // Only focus that is lost, on the title or on the message itself moves: a row in the sidebar keeps it.
      if (keyboard && (!at || at === document.body || at === heading.current || at.closest(".toast"))) {
        heading.current?.focus({ preventScroll: true });
        heading.current?.scrollIntoView({ block: "center" });
      }
      void undo().then(changed, (e: unknown) => show(errorLine(e)));
    };
    return {
      changed,
      done: (text, undo, ms, change) => {
        show(text, undo && undoThen(undo), ms);
        if (change === "answer") refresh();
        else changed();
      },
    };
  }, [refresh, reloadAccess, show, heading]);

  return { show, notify, retry };
}
