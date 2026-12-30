import { movesMade } from "./router.tsx";

/** A shortcut only counts on the same screen and for three seconds, including while its keys load. */
export function freshKey(e: KeyboardEvent, move: number): boolean {
  return move === movesMade() && performance.now() - e.timeStamp < 3000;
}

/** Fields that already own their typing, even while shortcuts load. */
export function typingIn(t: EventTarget | null): boolean {
  if (!(t instanceof HTMLElement)) return false;
  return (
    t.isContentEditable ||
    t instanceof HTMLTextAreaElement ||
    t instanceof HTMLSelectElement ||
    (t instanceof HTMLInputElement && !["checkbox", "radio", "button"].includes(t.type))
  );
}

/** A modal dialog is open: the page under it takes no keys, even when focus has fallen back to <body>. */
export function modalOpen(): boolean {
  return !!document.querySelector('[role="dialog"][aria-modal="true"]');
}
