import { useEffect, useId, useRef, type ReactNode } from "react";
import { focusables, trapTab } from "@cadenza/ui-web";
import "./ui.css";

/**
 * A dialog centred in the window that scrolls inside itself (plan §5.2): for
 * anything you fill in or confirm. Esc or a click outside closes it, Tab
 * stays inside, and focus goes back to where it was when it closes.
 */
export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  const close = useRef(onClose);
  const titleId = useId();

  useEffect(() => {
    close.current = onClose;
  });

  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    const el = box.current;
    const first = el?.querySelector<HTMLElement>("[data-autofocus]") ?? (el && focusables(el)[0]);
    first?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        close.current();
      } else if (el) trapTab(e, el);
    };
    document.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("keydown", onKey, true);
      before?.focus?.();
    };
  }, []);

  return (
    <div className="cz-scrim">
      <button type="button" className="cz-scrim-close" tabIndex={-1} aria-hidden="true" onClick={onClose} />
      <div className="cz-dialog" role="dialog" aria-modal="true" aria-labelledby={titleId} ref={box}>
        <div className="cz-dialog-head">
          <h2 id={titleId}>{title}</h2>
          <button type="button" className="cz-icon-btn" aria-label="Close" onClick={onClose}>
            ×
          </button>
        </div>
        <div className="cz-dialog-body">{children}</div>
      </div>
    </div>
  );
}
