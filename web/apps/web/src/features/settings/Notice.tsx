import { useCallback, useEffect, useRef, useState } from "react";

/** A short message after an action, with Undo when the action can be undone. */
export interface NoticeMessage {
  text: string;
  undo?: () => void;
}

/** Shows what Settings just did; announced to screen readers. */
export function Notice({ message, onDone }: { message: NoticeMessage | null; onDone: () => void }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    raise(ref.current, !!message);
    if (!message) return;
    const t = setTimeout(onDone, 5000);
    return () => clearTimeout(t);
  }, [message, onDone]);
  return (
    <div ref={ref} className="set-notice" role="status" aria-live="polite" popover="manual">
      {message && (
        <>
          <span>{message.text}</span>
          {message.undo && (
            <button
              type="button"
              className="ghost"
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
}

/**
 * Puts the notice in the top layer, above a dialog that is open, so its Undo
 * stays reachable and it isn't hidden behind the backdrop. Browsers without
 * popovers show it in the page.
 */
function raise(el: HTMLDivElement | null, show: boolean): void {
  if (!el || typeof el.showPopover !== "function") return;
  if (el.matches(":popover-open")) el.hidePopover();
  if (show) el.showPopover();
}

/** The current notice and a function to show a new one. */
export function useNotice() {
  const [message, setMessage] = useState<NoticeMessage | null>(null);
  const say = useCallback((text: string, undo?: () => void) => setMessage({ text, undo }), []);
  const clear = useCallback(() => setMessage(null), []);
  return { message, say, clear };
}

/** Tells the person what happened; sections take it as a prop. */
export type Say = (text: string, undo?: () => void) => void;
