/**
 * Puts text on the clipboard. A page on plain HTTP, like a source on your network, has no Clipboard API: there the
 * text is copied from a hidden selection, and when that fails too the caller selects it and shows copyKeysHint().
 */
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return copyFromSelection(text);
  }
}

function copyFromSelection(text: string): boolean {
  const from = document.activeElement as HTMLElement | null;
  const area = document.createElement("textarea");
  area.value = text;
  // Read-only keeps a phone's keyboard closed; fixed and transparent keeps the page from jumping.
  area.readOnly = true;
  area.setAttribute("aria-hidden", "true");
  area.style.cssText = "position:fixed;top:0;left:0;opacity:0";
  // Inside an open dialog when there is one: a modal lets nothing outside it take the selection.
  (document.querySelector('[aria-modal="true"]') ?? document.body).append(area);
  try {
    area.focus({ preventScroll: true });
    area.select();
    area.setSelectionRange(0, text.length);
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    area.remove();
    from?.focus?.();
  }
}

/** Selects an element's text, for when nothing could copy it: the keys in copyKeysHint() then do. */
export function selectText(el: HTMLElement): void {
  if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
    el.focus();
    el.select();
    return;
  }
  const range = document.createRange();
  range.selectNodeContents(el);
  const selection = getSelection();
  selection?.removeAllRanges();
  selection?.addRange(range);
}

/** What to do once the text is selected: "Press Ctrl+C to copy." (⌘ on Apple devices), or by hand on a touch screen. */
export function copyKeysHint(): string {
  if (window.matchMedia?.("(hover: none) and (pointer: coarse)").matches) return "Touch and hold the selection, then tap Copy.";
  return `Press ${/Mac|iPhone|iPad/.test(navigator.userAgent) ? "⌘" : "Ctrl+"}C to copy.`;
}
