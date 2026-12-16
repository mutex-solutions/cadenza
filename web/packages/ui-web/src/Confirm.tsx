import { useState, type ReactNode } from "react";
import { Dialog } from "./Dialog.tsx";
import { ErrorText } from "./ErrorText.tsx";

export interface ConfirmProps {
  title: string;
  children: ReactNode;
  confirmLabel: string;
  cancelLabel?: string;
  danger?: boolean;
  /** Runs the action; a failure keeps the dialog open and shows the error. */
  onConfirm: () => Promise<void>;
  onClose: () => void;
}

/** A dialog that asks before a final action, keeping the error if the action fails. */
export function Confirm({ title, children, confirmLabel, cancelLabel = "Cancel", danger, onConfirm, onClose }: ConfirmProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const confirm = async () => {
    setBusy(true);
    setError(null);
    try {
      await onConfirm();
      onClose();
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog title={title} onClose={onClose}>
      <div className="dlg-confirm">{children}</div>
      <ErrorText error={error} />
      <div className="dlg-actions">
        <button type="button" className="dlg-btn" onClick={onClose}>
          {cancelLabel}
        </button>
        <button
          type="button"
          className={`dlg-btn${danger ? " dlg-btn-danger" : " dlg-btn-primary"}`}
          disabled={busy}
          onClick={() => void confirm()}
        >
          {confirmLabel}
        </button>
      </div>
    </Dialog>
  );
}
