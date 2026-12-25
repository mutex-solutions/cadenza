import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

/** A short message after an action, with Undo when the action can be undone. */
export interface NoticeMessage {
  text: string;
  undo?: () => void;
}

/** Shows what Settings just did; announced to screen readers. */
export function Notice({ message, onDone }: { message: NoticeMessage | null; onDone: () => void }) {
  const ref = useRef<HTMLDivElement>(null);
  const host = useDialogHost(message);
  useEffect(() => {
    raise(ref.current, !!message);
    if (!message) return;
    // It waits for someone who is on its Undo.
    const t = setInterval(() => !ref.current?.contains(document.activeElement) && onDone(), 5000);
    return () => clearInterval(t);
    // host: the notice moved in or out of a dialog and is shown again there.
  }, [message, onDone, host]);
  const notice = (
    <div ref={ref} className="set-notice" role="status" aria-live="polite" popover="manual">
      {message && (
        <>
          <span>{message.text}</span>
          {message.undo && (
            <button
              type="button"
              className="linkbtn"
              onClick={() => {
                message.undo?.();
                onDone();
              }}
            >
              Undo
            </button>
          )}
        </>
      )}
    </div>
  );
  return host ? createPortal(notice, host) : notice;
}

/**
 * Outside an open modal dialog everything is inert, the top layer too: while one is open the notice goes inside it,
 * so its Undo can be pressed. Looked up after the change is on screen, and given up when that dialog goes.
 */
function useDialogHost(message: NoticeMessage | null): HTMLDialogElement | null {
  const [host, setHost] = useState<HTMLDialogElement | null>(null);
  useLayoutEffect(() => {
    const open = message ? document.querySelectorAll<HTMLDialogElement>("dialog[open]") : [];
    const d = open[open.length - 1] ?? null;
    setHost(d);
    if (!d) return;
    const gone = new MutationObserver(() => !d.isConnected && setHost(null));
    gone.observe(document.body, { childList: true, subtree: true });
    return () => gone.disconnect();
  }, [message]);
  return host;
}

/**
 * Puts the notice in the top layer, above an open dialog, so it isn't hidden behind the backdrop. Browsers without
 * popovers show it in the page.
 */
function raise(el: HTMLDivElement | null, show: boolean): void {
  if (!el || typeof el.showPopover !== "function") return;
  if (el.matches(":popover-open")) el.hidePopover();
  if (show) el.showPopover();
}

export function useNotice() {
  const [message, setMessage] = useState<NoticeMessage | null>(null);
  const say = useCallback((text: string, undo?: () => void) => setMessage({ text, undo }), []);
  const clear = useCallback(() => setMessage(null), []);
  return { message, say, clear };
}

/** Tells the person what happened; sections take it as a prop. */
export type Say = (text: string, undo?: () => void) => void;
