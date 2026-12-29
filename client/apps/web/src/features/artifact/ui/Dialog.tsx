import { useEffect, useId, useLayoutEffect, useRef, type ReactNode } from "react";
import { composing, focusables, trapTab, useOpeningClick } from "@cadenza/ui-web";
import "./iconButton.css";
import "./ui.css";

/** The open ones, the last opened on top: each listens on the page, and only that one acts. */
const opened: HTMLElement[] = [];

/**
 * A centred dialog that scrolls inside itself; Tab stays inside, and focus goes back to where it was on close. At an
 * edge it leaves what is under it in sight.
 */
export function Dialog({
  title,
  shortTitle,
  edge,
  onClose,
  children,
}: {
  title: string;
  shortTitle?: string;
  edge?: "top" | "bottom";
  onClose: () => void;
  children: ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  const close = useRef(onClose);
  const titleId = useId();
  // Keep the full accessible name when the two-line limit would cut the page name off.
  const fitTitle = (heading: HTMLHeadingElement | null) => {
    if (!heading || !shortTitle || shortTitle === title) return;
    const fit = () => {
      heading.textContent = title;
      if (heading.scrollHeight > heading.clientHeight) heading.textContent = shortTitle;
    };
    fit();
    if (typeof ResizeObserver === "undefined" || !heading.parentElement) return;
    const observer = new ResizeObserver(fit);
    observer.observe(heading.parentElement);
    return () => observer.disconnect();
  };
  useOpeningClick();

  useEffect(() => {
    close.current = onClose;
  });

  // Layout effect: Esc counts from the moment the dialog is on the page.
  useLayoutEffect(() => {
    const el = box.current;
    if (el) opened.push(el);
    const onKey = (e: KeyboardEvent) => {
      if (composing(e) || el !== opened.at(-1)) return;
      if (e.key === "Escape") {
        e.stopPropagation();
        close.current();
      } else if (el) trapTab(e, el);
    };
    document.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("keydown", onKey, true);
      if (el) opened.splice(opened.indexOf(el), 1);
    };
  }, []);

  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    const el = box.current;
    const first = el?.querySelector<HTMLElement>("[data-autofocus]") ?? (el && focusables(el)[0]);
    first?.focus();
    return () => before?.focus?.();
  }, []);

  return (
    <div className={edge ? `cz-scrim clear ${edge}` : "cz-scrim"}>
      <button type="button" className="cz-scrim-close" tabIndex={-1} aria-hidden="true" onClick={onClose} />
      <div className="cz-dialog" role="dialog" aria-modal="true" aria-labelledby={titleId} ref={box}>
        <div className="cz-dialog-head">
          <h2 id={titleId} ref={fitTitle} aria-label={shortTitle ? title : undefined}>
            {title}
          </h2>
          <button type="button" className="cz-icon-btn" aria-label="Close" onClick={onClose}>
            ×
          </button>
        </div>
        <div className="cz-dialog-body">{children}</div>
      </div>
    </div>
  );
}
