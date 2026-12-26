/** What the keyboard does in the window of an opened picture. */
import type { Stage } from "./media-stage.ts";

/** Keys that move the picture or change its size. Space on a button is that button's. */
export function stageKey(stage: Stage, key: string, onButton: boolean): boolean {
  const keys: Record<string, () => void> = {
    "+": () => stage.zoomBy(1.5),
    "=": () => stage.zoomBy(1.5),
    "-": () => stage.zoomBy(1 / 1.5),
    "0": () => stage.showWhole(),
    ArrowDown: () => stage.scroll(0.2),
    ArrowUp: () => stage.scroll(-0.2),
    PageDown: () => stage.scroll(0.9),
    PageUp: () => stage.scroll(-0.9),
    Home: () => stage.scroll(-1000),
    End: () => stage.scroll(1000),
    ...(onButton ? {} : { " ": () => stage.scroll(0.9) }),
  };
  const run = Object.hasOwn(keys, key) ? keys[key] : undefined;
  run?.();
  return !!run;
}

/** Tab goes round inside the window. */
export function keepFocus(e: KeyboardEvent, box: HTMLElement): void {
  const stops = [...box.querySelectorAll<HTMLElement>("button, video, [tabindex='0']")].filter(
    (el) => !(el as HTMLButtonElement).disabled && !el.closest("[hidden], [inert]"),
  );
  const on = box.ownerDocument.activeElement;
  const [first, last] = [stops[0], stops[stops.length - 1]];
  const lost = !box.contains(on);
  const atEnd = e.shiftKey ? on === first || on === box : on === last;
  const to = lost || atEnd ? (e.shiftKey ? last : first) : undefined;
  if (!to) return;
  e.preventDefault();
  to.focus();
}

/** Hides what lies around the window from a screen reader that doesn't know aria-modal; returns the way back. */
export function quietAround(to: HTMLElement): () => void {
  const others = ([...to.children] as HTMLElement[]).filter((el) => !el.inert);
  for (const el of others) el.inert = true;
  return () => {
    for (const el of others) el.inert = false;
  };
}

/** Words longer than their place are a stop of the keyboard, which scrolls them. */
export function reachLong(words: HTMLElement): void {
  if (words.scrollHeight > words.clientHeight + 1) words.tabIndex = 0;
  else words.removeAttribute("tabindex");
}
