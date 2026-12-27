/** Keeps the keyboard's place when the control that had focus goes away, or is switched off while it saves. */
import { focusables } from "@cadenza/ui-web";

/** A screen that places focus itself does it within this time. */
const SETTLE_MS = 100;
/** A control still switched off after this isn't coming back soon. */
const SAVE_MS = 3000;

const TYPING = "input:not([type=radio], [type=checkbox], [type=button]), textarea, select";
/** Does something at once: the next Enter would decline, delete or send what nobody chose. */
const ACTS = "button:not([role=radio], [role=tab], [aria-haspopup], [aria-expanded])";
/** What such a button is about: it takes the focus instead, and Tab goes on to its buttons. */
const PLACE = "li, [role=group], [role=dialog], section[aria-label], section[aria-labelledby]";
const MODAL = "[role='dialog'][aria-modal='true'], dialog[open]";

function take(el: HTMLElement): boolean {
  el.focus({ preventScroll: true });
  return document.activeElement === el;
}

/** Focus on a control in a container that is still there, or on what it is about when it would act. */
function stand(el: HTMLElement, main: Element | null): boolean {
  if (el.matches(TYPING)) return false;
  if (!el.matches(ACTS)) return take(el);
  const place = el.closest<HTMLElement>(PLACE);
  if (!place || place.contains(main)) return false;
  if (!place.hasAttribute("tabindex")) place.tabIndex = -1;
  return take(place);
}

/** The dialog in front, or the screen's title. */
function takeFront(): void {
  const modal = [...document.querySelectorAll<HTMLElement>(MODAL)].at(-1);
  if (modal) {
    focusables(modal).some(take);
    return;
  }
  const title = document.querySelector<HTMLElement>("#main :is(h1, h2)");
  if (!title) return;
  if (!title.hasAttribute("tabindex")) title.tabIndex = -1;
  take(title);
}

/**
 * Watches the page until the returned function is called. Only for someone using the keyboard: after a click or a tap
 * nothing moves. Never into a field to type in, where the next single-key shortcut would become text.
 */
export function keepFocus(): () => void {
  /** What had focus, then everything it sits in. */
  let was: HTMLElement[] = [];
  /** What came after each of them. */
  let after: (Element | null)[] = [];
  let where = "";
  let since = 0;
  let keyboard = false;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const lost = () => !document.activeElement || document.activeElement === document.body;

  const settle = () => {
    timer = undefined;
    const [el, ...around] = was;
    if (!el || !lost()) return;
    // Another screen: it places focus itself.
    if (!keyboard || location.pathname !== where) {
      was = [];
      return;
    }
    if (el.isConnected && !el.matches(":disabled") && take(el)) return;
    if (el.isConnected && Date.now() - since < SAVE_MS) {
      timer = setTimeout(settle, SETTLE_MS);
      return;
    }
    // Of a row that is gone, the next one comes first.
    const next = after[was.findLastIndex((a) => !a.isConnected)];
    was = [];
    const main = document.querySelector("#main");
    const near = [next, ...around].filter((a) => a instanceof HTMLElement && a.isConnected && !a.contains(main) && a !== document.body);
    if (!near.some((a) => focusables(a as HTMLElement).some((f) => stand(f, main)))) takeFront();
  };
  const seen = new MutationObserver(() => {
    if (!was[0] || timer !== undefined || !(lost() || was[0].matches(":disabled"))) return;
    since = Date.now();
    timer = setTimeout(settle, SETTLE_MS);
  });

  const has = (target: EventTarget | null) => {
    was = [];
    for (let el = target instanceof HTMLElement ? target : null; el; el = el.parentElement) was.push(el);
    after = was.map((el) => el.nextElementSibling);
    where = location.pathname;
  };
  const onFocus = (e: FocusEvent) => has(e.target);
  const onBlur = (e: FocusEvent) => {
    const el = was[0];
    // Left on purpose, unless the control is about to be gone or is switched off: known once this change is done.
    if (!e.relatedTarget && el) queueMicrotask(() => was[0] === el && el.isConnected && !el.matches(":disabled") && (was = []));
  };
  const onKey = () => (keyboard = true);
  const onPointer = () => (keyboard = false);

  // It has a file of its own: something may have focus by then, and the ring shows whether the keyboard put it there.
  if (!lost()) {
    has(document.activeElement);
    keyboard = !!document.activeElement?.matches(":focus-visible");
  }
  document.addEventListener("focusin", onFocus);
  document.addEventListener("focusout", onBlur);
  document.addEventListener("keydown", onKey, true);
  document.addEventListener("pointerdown", onPointer, true);
  seen.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ["disabled"] });
  return () => {
    clearTimeout(timer);
    seen.disconnect();
    document.removeEventListener("focusin", onFocus);
    document.removeEventListener("focusout", onBlur);
    document.removeEventListener("keydown", onKey, true);
    document.removeEventListener("pointerdown", onPointer, true);
  };
}
