import { useEffect, useRef } from "react";
import { errorParts } from "@cadenza/app-transport";

/**
 * Shows an error in plain words, with the server's fix when it gives one and an optional retry. In a dialog longer than
 * the screen it scrolls into view when it appears.
 */
export function ErrorText({ error, onRetry, retryLabel = "Try again" }: { error: unknown; onRetry?: () => void; retryLabel?: string }) {
  const line = useRef<HTMLParagraphElement>(null);
  const shown = !!error;
  useEffect(() => {
    if (shown && line.current?.closest("[role=dialog], dialog")) line.current.scrollIntoView?.({ block: "nearest" });
  }, [shown]);
  if (!error) return null;
  const { message: msg, fix } = errorParts(error);
  return (
    <p className="error" role="alert" ref={line}>
      {msg}
      {fix && <span className="fix">{fix}</span>}
      {onRetry && (
        <button type="button" className="error-retry" onClick={onRetry}>
          {retryLabel}
        </button>
      )}
    </p>
  );
}
