import { useEffect, useId, useRef, type ReactNode } from "react";
import { Icon } from "@cadenza/ui-web";

/**
 * A dialog centred in the window that scrolls inside itself, drawn like the
 * shared Dialog (a sheet from the bottom on a phone). The native <dialog>
 * keeps Tab inside and closes on Esc; closing tells the parent, which stops
 * rendering it.
 */
export function Dialog({ title, onClose, children }: { title: ReactNode; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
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
