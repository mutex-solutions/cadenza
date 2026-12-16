import { ApiError } from "@cadenza/app-transport";

/**
 * Shows an error in plain words, with the server's fix when it gives one,
 * and an optional retry for loads that failed.
 */
export function ErrorText({ error, onRetry, retryLabel = "Try again" }: { error: unknown; onRetry?: () => void; retryLabel?: string }) {
  if (!error) return null;
  const msg = error instanceof Error ? error.message : String(error);
  const fix = error instanceof ApiError ? error.fix : undefined;
  return (
    <p className="error" role="alert">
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
