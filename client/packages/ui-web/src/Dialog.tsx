import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { focusables, trapTab } from "./focus.ts";
import { composing } from "./composing.ts";
import { Icon } from "./Icon.tsx";
import { useOpeningClick } from "./useOpeningClick.ts";

export interface DialogProps {
  title: string;
  /** Full name when part of it scrolls with the body instead of staying in the heading. */
  label?: string;
  onClose: () => void;
  children: ReactNode;
  /** Goes back to the view before this one, with a button in front of the title. */
  onBack?: () => void;
  /** Extra class on the box, e.g. for a wider dialog. */
  className?: string;
}

/** Where focus was when each dialog opened, by its box. */
const openedFrom = new WeakMap<Element, HTMLElement | null>();

/** What takes focus when a dialog closes. Opened in one that has gone since, it goes to where that one came from. */
function wayBack(from: HTMLElement | null): HTMLElement | null {
  let to = from;
  while (to && !to.isConnected) to = openedFrom.get(to.closest('[role="dialog"]') ?? to) ?? null;
  return to;
}

/**
 * A dialog for anything you fill in or confirm; below 40rem it is a sheet from the bottom. Tab stays inside and
 * focus goes back where it was on close.
 */
export function Dialog({ title, label, onClose, onBack, children, className }: DialogProps) {
  const id = useId();
  const box = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const pressedBeside = useRef(false);
  useOpeningClick();
  // Read before the content mounts: a field in it with autofocus has the focus by the time effects run.
  const [from] = useState(() => document.activeElement as HTMLElement | null);

  useEffect(() => {
    const el = box.current;
    const inner = body.current;
    if (el) openedFrom.set(el, from);
    // Nothing in it takes focus: the content itself does, so the arrows can scroll it.
    if (inner && !focusables(inner).length) {
      inner.tabIndex = 0;
      inner.setAttribute("role", "group");
      inner.setAttribute("aria-labelledby", id);
    }
    if (el) (focusables(el).find((f) => !f.classList.contains("dlg-x")) ?? el).focus();
    return () => wayBack(from)?.focus?.();
  }, [from, id]);

  // A click that removes the focused control (Cancel on an inline confirm) drops focus to <body>; Esc then still
  // closes the dialog in front rather than reaching the page under it.
  const closeRef = useRef(onClose);
  closeRef.current = onClose;
  // Layout effect: Esc counts from the moment the dialog is on the page.
  useLayoutEffect(() => {
    const onDocKey = (e: globalThis.KeyboardEvent) => {
      if (composing(e) || e.key !== "Escape" || e.defaultPrevented) return;
      if (e.target instanceof Element && e.target.closest('[role="dialog"], [role="menu"]')) return;
      const modals = document.querySelectorAll('[role="dialog"][aria-modal="true"]');
      if (modals[modals.length - 1] !== box.current) return;
      e.preventDefault();
      closeRef.current();
    };
    document.addEventListener("keydown", onDocKey);
    return () => document.removeEventListener("keydown", onDocKey);
  }, []);

  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (composing(e.nativeEvent)) return;
    if (e.key === "Escape") {
      e.stopPropagation();
      onClose();
      return;
    }
    if (box.current) trapTab(e, box.current);
  };

  return createPortal(
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- for the mouse; Esc and × close it too
    <div
      className="dlg-scrim"
      onPointerDown={(e) => (pressedBeside.current = e.target === e.currentTarget)}
      // Only a press that also began here: selecting text past the dialog's edge ends in a click on the scrim.
      onClick={(e) => pressedBeside.current && e.target === e.currentTarget && onClose()}
    >
      {/* eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- the dialog keeps Tab inside and closes on Esc (WAI-ARIA dialog pattern) */}
      <div
        ref={box}
        role="dialog"
        aria-modal="true"
        aria-label={label}
        aria-labelledby={label ? undefined : id}
        tabIndex={-1}
        className={`dlg${className ? ` ${className}` : ""}`}
        onKeyDown={onKey}
      >
        <div className="dlg-h">
          {onBack && (
            <button type="button" className="ibtn dlg-back" aria-label="Back" onClick={onBack}>
              <Icon name="chev" size={20} />
            </button>
          )}
          <h2 id={id}>{title}</h2>
          <button type="button" className="ibtn dlg-x" aria-label="Close" onClick={onClose}>
            <Icon name="close" size={20} />
          </button>
        </div>
        <div className="dlg-b" ref={body}>
          {children}
        </div>
      </div>
    </div>,
    document.body,
  );
}
