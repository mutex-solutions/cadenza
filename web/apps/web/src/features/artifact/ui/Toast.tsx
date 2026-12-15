import type { ToastState } from "./useToast.ts";

/** The message line after an action, with its Undo; announced to screen readers. */
export function Toast({ toast, onUndo }: { toast: ToastState | null; onUndo: () => void }) {
  return (
    <div className="cz-toast-slot" role="status" aria-live="polite">
      {toast && (
        <div className="cz-toast">
          <span>{toast.text}</span>
          {toast.undo && (
            <button type="button" onClick={onUndo}>
              Undo
            </button>
          )}
        </div>
      )}
    </div>
  );
}
