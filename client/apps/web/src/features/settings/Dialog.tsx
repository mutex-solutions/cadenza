import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { Icon, useOpeningClick } from "@cadenza/ui-web";

/** A native <dialog> drawn like the shared Dialog; closing tells the parent, which stops rendering it, and focus goes back. */
export function Dialog({ title, onClose, children }: { title: ReactNode; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  useOpeningClick();
  // Read before the content mounts: a field in it with autofocus has the focus by the time effects run.
  const [from] = useState(() => document.activeElement as HTMLElement | null);
  useEffect(() => {
    const d = ref.current;
    if (!d || d.open) return;
    // React focuses an autoFocus field before the dialog opens; showModal
    // then moves focus to the first button, so put it back.
    const wanted = d.contains(document.activeElement) ? document.activeElement : null;
    if (typeof d.showModal === "function") d.showModal();
    else d.setAttribute("open", "");
    if (wanted instanceof HTMLElement) wanted.focus();
  }, []);
  // The browser gives focus back only when a dialog closes, and this one is taken away open.
  useEffect(() => () => from?.focus?.(), [from]);
  return (
    <dialog
      ref={ref}
      className="set-dialog dlg"
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
    >
      <div className="dlg-h">
        <h2 id={titleId}>{title}</h2>
        <button type="button" className="ibtn dlg-x" onClick={onClose} aria-label="Close">
          <Icon name="close" size={20} />
        </button>
      </div>
      <div className="dlg-b">{children}</div>
    </dialog>
  );
}
