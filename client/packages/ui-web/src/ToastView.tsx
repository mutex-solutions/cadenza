import { useSyncExternalStore } from "react";
import type { Toaster } from "./toaster.ts";

/** Shows the Toaster's message; it is spoken by screen readers (role=status). */
export function ToastView({ toaster }: { toaster: Toaster }) {
  const t = useSyncExternalStore(toaster.subscribe, toaster.getState);
  return (
    <div
      className={`toast${t ? " on" : ""}`}
      role="status"
      aria-live="polite"
      onPointerEnter={() => toaster.hold(true)}
      onPointerLeave={() => toaster.hold(false)}
      onFocus={() => toaster.hold(true)}
      onBlur={() => toaster.hold(false)}
    >
      {t && (
        <>
          <span>{t.text}</span>
          {t.undo && (
            <button type="button" onClick={(event) => toaster.undo(event.detail === 0)}>
              Undo
            </button>
          )}
          {t.open && (
            <button
              type="button"
              onClick={() => {
                toaster.dismiss();
                t.open?.();
              }}
            >
              {t.openLabel ?? "Open"}
            </button>
          )}
        </>
      )}
    </div>
  );
}
