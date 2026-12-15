import { useCallback, useEffect, useState } from "react";

/** A short message after an action, with Undo when the action can be undone. */
export interface NoticeMessage {
  text: string;
  undo?: () => void;
}

/** Shows what Settings just did; announced to screen readers. */
export function Notice({ message, onDone }: { message: NoticeMessage | null; onDone: () => void }) {
  useEffect(() => {
    if (!message) return;
    const t = setTimeout(onDone, 5000);
    return () => clearTimeout(t);
  }, [message, onDone]);
  return (
    <div className="set-notice" role="status" aria-live="polite">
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

/** The current notice and a function to show a new one. */
export function useNotice() {
  const [message, setMessage] = useState<NoticeMessage | null>(null);
  const say = useCallback((text: string, undo?: () => void) => setMessage({ text, undo }), []);
  const clear = useCallback(() => setMessage(null), []);
  return { message, say, clear };
}

/** Tells the person what happened; sections take it as a prop. */
export type Say = (text: string, undo?: () => void) => void;
