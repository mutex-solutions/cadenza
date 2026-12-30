// Keep page focus and refresh the same data after retry, save or undo.
import { errorLine } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useCallback, useEffect, useLayoutEffect, useMemo, useState, type RefObject } from "react";
import { useServices } from "../../app/services.tsx";
import type { Notify } from "./notify.ts";
import { useKeepFocus } from "./useKeepFocus.ts";
import { useRetryWhenBack } from "./useRetryWhenBack.ts";

interface Page {
  heading: RefObject<HTMLHeadingElement | null>;
  column: RefObject<HTMLElement | null>;
  loaded: boolean;
  view?: ThreadView;
  failed: boolean;
  refresh: () => void;
  reloadAccess: () => Promise<void>;
  askWhose: () => void;
  redraw: () => void;
}
export function useArtifactFeedback({ heading, column, loaded, view, failed, refresh, reloadAccess, askWhose, redraw }: Page) {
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
  const [reopening, setReopening] = useState<Notify["reopening"]>();
  useEffect(() => {
    if (!reopening || view?.replies.some((r) => r.id === reopening.reply)) return;
    let active = true;
    const clear = () => {
      if (active) setReopening((current) => (current === reopening ? undefined : current));
    };
    void reopening.wait.then(clear, clear);
    return () => {
      active = false;
    };
  }, [view, reopening]);
  // Delivery can arrive with the first refresh or later. Never replace a newer message.
  const [sent, setSent] = useState<{ reply: string; id: number }>();
  useLayoutEffect(() => {
    const message = toaster.getState();
    if (sent && message?.id === sent.id && view?.replies.some((r) => r.id === sent.reply && r.delivered)) {
      toaster.show(message.text);
    }
  }, [sent, toaster, view]);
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
      reopening,
      reopen(question, reply, wait) {
        const next = { question, reply, wait };
        setReopening(next);
        void wait.catch(() => setReopening((current) => (current === next ? { ...next, failed: true } : current)));
      },
      done: (text, undo, ms, answer) => {
        show(text, undo && undoThen(undo), ms);
        const message = toaster.getState();
        if (answer && message) setSent({ reply: answer.reply, id: message.id });
        if (answer && !answer.review) refresh();
        else changed();
      },
    };
  }, [refresh, reloadAccess, show, heading, reopening, toaster]);

  return { show, notify, retry };
}
