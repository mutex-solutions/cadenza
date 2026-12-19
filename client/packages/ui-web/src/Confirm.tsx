import { useRef, useState, type ReactNode } from "react";
import { Button } from "./Button.tsx";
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

/**
 * A dialog that asks before a final action, keeping the error if the action
 * fails. While the action runs it can't be dismissed (Cancel, Esc, × and a
 * click outside do nothing): closing would hide an action that still
 * finishes, and let another one start beside it.
 */
export function Confirm({ title, children, confirmLabel, cancelLabel = "Cancel", danger, onConfirm, onClose }: ConfirmProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  // A ref as well as state: a second click or key can arrive before React re-renders with busy.
  const running = useRef(false);
  const dismiss = () => {
    if (!running.current) onClose();
  };
  const confirm = async () => {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setError(null);
    try {
      await onConfirm();
      onClose();
    } catch (e) {
      setError(e);
    } finally {
      running.current = false;
      setBusy(false);
    }
  };
  return (
    <Dialog title={title} onClose={dismiss}>
      <div className="dlg-hint">{children}</div>
      <ErrorText error={error} />
      <div className="dlg-actions">
        <Button disabled={busy} onClick={dismiss}>
          {cancelLabel}
        </Button>
        <Button variant={danger ? "danger" : "pri"} busy={busy} onClick={() => void confirm()}>
          {confirmLabel}
        </Button>
      </div>
    </Dialog>
  );
}
