/** Text between a shortcut and its field. Never send key events to a newly opened control. */
import { composing } from "@cadenza/ui-web";
import type { KeyId } from "@cadenza/keys";
import { flushSync } from "react-dom";
import { movesMade, subscribe } from "./router.tsx";
import { modalOpen, typingIn } from "./keyTarget.ts";
import { getTrouble, onTrouble } from "./staleChunks.ts";

const FRESH_MS = 3000;
const WRITING = ".cz-write textarea[data-autofocus], .cz-dialog input[data-autofocus], .cz-ask textarea";

export interface Kept {
  e: KeyboardEvent;
  move: number;
  ids: readonly KeyId[];
  cancelled?: boolean;
  opening?: boolean;
}

/** Menus and dialogs (including native ones) handle their own keys; the app's shortcuts wait until they close. */
export function insidePopup(t: EventTarget | null): boolean {
  return t instanceof Element && !!t.closest('[role="dialog"], [role="menu"], dialog[open]');
}

function blocked(e: KeyboardEvent): boolean {
  const at = document.activeElement;
  return modalOpen() || (at !== e.target && (typingIn(at) || insidePopup(at)));
}

function typed(text: string, e: KeyboardEvent): string {
  if (composing(e) || e.ctrlKey || e.metaKey || e.altKey || typingIn(e.target)) return text;
  if (e.key === "Backspace") return [...text].slice(0, -1).join("");
  return [...e.key].length === 1 ? text + e.key : text;
}

function insert(field: Element, text: string) {
  if (!text || document.activeElement !== field || !(field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement)) return;
  const start = field.selectionStart ?? 0;
  const value = field.value.slice(0, start) + text + field.value.slice(field.selectionEnd ?? start);
  // Use the native setter so React sees the change when it receives the input event.
  const proto = field instanceof HTMLInputElement ? HTMLInputElement.prototype : HTMLTextAreaElement.prototype;
  Reflect.set(proto, "value", value, field);
  field.setSelectionRange(start + text.length, start + text.length);
  field.dispatchEvent(new Event("input", { bubbles: true }));
}

let pending: { key?: Kept; take(e: KeyboardEvent): void; cancel(): void } | undefined;

export function cancelField() {
  pending?.cancel();
}

/** A command that actually has to wait (a file, a screen, or the artifact's menu). */
export function waitForField(selector: string, close: () => void, key?: Kept) {
  cancelField();
  const request = new AbortController();
  const move = movesMade();
  const options = { capture: true, signal: request.signal };
  let text = "";
  const off = subscribe(() => {
    if (movesMade() !== move) cancel();
  });
  const heard = onTrouble(() => {
    if (getTrouble() === "reload") cancel();
  });
  function stop() {
    pending = undefined;
    off();
    heard();
    request.abort();
  }
  function cancel() {
    if (request.signal.aborted) return;
    stop();
    close();
  }
  function take(e: KeyboardEvent) {
    if (e.key === "Escape" && !composing(e)) return cancel();
    text = typed(text, e);
  }
  pending = { key, take, cancel };
  window.addEventListener("pointerdown", cancel, options);
  window.addEventListener("pagehide", cancel, options);
  window.addEventListener(
    "focusin",
    (e) => {
      const field = e.target;
      if ((key && !key.opening) || !(field instanceof Element) || !field.matches(selector)) return cancel();
      stop();
      // Let the field finish selecting its old value first.
      queueMicrotask(() => {
        if (move === movesMade()) insert(field, text);
      });
    },
    options,
  );
  window.addEventListener(
    "keydown",
    (e) => {
      if (e.key === "Tab") return cancel();
      if (typingIn(e.target) && e.key !== "Escape" && e.key !== "Enter") return;
      e.stopImmediatePropagation();
      if (!composing(e)) e.preventDefault();
      take(e);
    },
    options,
  );
  return cancel;
}

/** c and r can open Comment, Request changes or Rename once the page knows whose artifact this is. */
export function awaitField(key: Kept) {
  if (key.ids.includes("comment") || key.ids.includes("request")) {
    waitForField(
      WRITING,
      () => {
        key.cancelled = true;
      },
      key,
    );
  }
}

/** Run each shortcut after the previous one has taken effect. Once a field opens, the rest is text. */
export function runKept(kept: Kept[], run: (key: Kept) => boolean | void) {
  for (const [i, key] of kept.entries()) {
    const { e, move } = key;
    const before = document.activeElement;
    const waiting = pending;
    const live = !key.cancelled && move === movesMade() && performance.now() - e.timeStamp < FRESH_MS && !blocked(e);
    key.opening = live;
    const opened = live && flushSync(() => run(key));
    // A delayed menu action with no matching field must not take any more typing.
    if (pending?.key === key) cancelField();
    if (!opened || key.ids.length) continue;
    const field = document.activeElement;
    const later = pending !== waiting ? pending : undefined;
    if (!later && (!field || field === before || !field.matches(`.cmd-q, .search-in input, ${WRITING}`))) continue;
    let text = "";
    for (const next of kept.slice(i + 1)) {
      if (next.move !== move || typingIn(next.e.target)) break;
      if (later) later.take(next.e);
      else text = typed(text, next.e);
      if (next.e.key === "Escape" && !composing(next.e)) return;
    }
    if (!later && field) insert(field, text);
    break;
  }
}
