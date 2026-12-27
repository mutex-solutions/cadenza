const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

/** Elements Tab can reach inside a container, in order. */
export function focusables(root: HTMLElement): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => !el.hasAttribute("hidden"));
}

/** Keeps Tab inside box: from the last control back to the first, and the other way. */
export function trapTab(e: Pick<KeyboardEvent, "key" | "shiftKey" | "preventDefault">, box: HTMLElement): void {
  if (e.key !== "Tab") return;
  const f = focusables(box);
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
}

/** Items of a menu (menuitem, menuitemradio, menuitemcheckbox) that can take focus. */
export function menuItems(root: HTMLElement): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>('[role^="menuitem"]:not([aria-disabled="true"])')];
}

/** Moves focus by `step` among items, wrapping around; returns the item focused. */
export function moveFocus(items: HTMLElement[], step: number): HTMLElement | undefined {
  if (!items.length) return undefined;
  const at = items.indexOf(document.activeElement as HTMLElement);
  const from = at < 0 ? (step > 0 ? -1 : 0) : at;
  const next = items[(((from + step) % items.length) + items.length) % items.length];
  next?.focus();
  return next;
}

/** Some browsers clear isComposing before the key that confirms the word. */
export function composing(e: KeyboardEvent): boolean {
  return e.isComposing || e.keyCode === 229;
}
