import { useEffect, useId, useRef, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { focusables } from "./focus.ts";

export interface DialogProps {
  title: string;
  onClose: () => void;
  children: ReactNode;
  /** Extra class on the box, e.g. for a wider dialog. */
  className?: string;
}

/**
 * A dialog centred in the window that scrolls inside itself (plan 5.2), for
 * anything you fill in or confirm. Tab stays inside; Esc and the × close it;
 * focus goes back where it was.
 */
export function Dialog({ title, onClose, children, className }: DialogProps) {
  const id = useId();
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const from = document.activeElement as HTMLElement | null;
    const el = box.current;
    if (el) (focusables(el).find((f) => !f.classList.contains("dlg-x")) ?? el).focus();
    return () => from?.focus?.();
  }, []);

  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === "Escape") {
      e.stopPropagation();
      onClose();
      return;
    }
    if (e.key !== "Tab" || !box.current) return;
    const f = focusables(box.current);
    const first = f[0];
    const last = f[f.length - 1];
    if (!first || !last) return;
    if (e.shiftKey && document.activeElement === first) {
      e.preventDefault();
      last.focus();
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault();
      first.focus();
    }
  };

  return createPortal(
    <div className="dlg-scrim" onPointerDown={(e) => e.target === e.currentTarget && onClose()}>
      {/* eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- the dialog keeps Tab inside and closes on Esc (WAI-ARIA dialog pattern) */}
      <div
        ref={box}
        role="dialog"
        aria-modal="true"
        aria-labelledby={id}
        tabIndex={-1}
        className={`dlg${className ? ` ${className}` : ""}`}
        onKeyDown={onKey}
      >
        <div className="dlg-h">
          <h2 id={id}>{title}</h2>
          <button type="button" className="ibtn dlg-x" aria-label="Close" onClick={onClose}>
            ×
          </button>
        </div>
        <div className="dlg-b">{children}</div>
      </div>
    </div>,
    document.body,
  );
}
