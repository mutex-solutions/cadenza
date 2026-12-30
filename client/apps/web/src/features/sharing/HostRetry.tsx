/** A background read uses the space it reserved. Unlike an action error it must not scroll the dialog. */
import { errorLine } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";

// When the answer replaces Try again, keep Tab in this dialog unless focus has already gone elsewhere.
function keepFocus(button: HTMLButtonElement | null) {
  if (!button) return;
  return () => {
    if (document.activeElement === button) button.closest<HTMLElement>('[role="dialog"]')?.focus({ preventScroll: true });
  };
}

export function HostRetry({ error, retry, subject }: { error: unknown; retry: () => void; subject?: string }) {
  if (!error) return null;
  return (
    <p className="error" role="alert">
      {errorLine(error)}
      <button
        ref={keepFocus}
        type="button"
        className="error-retry"
        aria-label={subject ? `${S.names.again}: ${subject}` : undefined}
        onClick={retry}
      >
        {S.names.again}
      </button>
    </p>
  );
}
