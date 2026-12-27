// Excalidraw owns the menu button and replaces it when it changes layouts.
import { S } from "@cadenza/strings";

export function boardMenu(board: HTMLDivElement | null) {
  if (!board) return;
  let trigger: HTMLButtonElement | null;
  let menu: Element | null;
  function sync() {
    const button = board?.querySelector<HTMLButtonElement>(".main-menu-trigger");
    if (!button) return;
    const list = button.nextElementSibling?.matches(".dropdown-menu") ? button.nextElementSibling : null;
    if (trigger === button && menu === list) return;
    trigger = button;
    menu = list;
    trigger.setAttribute("aria-label", S.drawing.menu);
    trigger.setAttribute("aria-haspopup", "menu");
    trigger.setAttribute("aria-expanded", String(!!menu));
    if (!menu) return;
    menu.setAttribute("role", "menu");
    menu.setAttribute("aria-label", S.drawing.menu);
    const items = menu.querySelectorAll<HTMLButtonElement>(".dropdown-menu-item");
    for (const item of items) item.setAttribute("role", "menuitem");
    if (document.activeElement === trigger) items[0]?.focus();
  }
  function key(event: KeyboardEvent) {
    if (!trigger || !(event.target instanceof Element)) return;
    if (event.target !== trigger && !menu?.contains(event.target)) return;
    // Preserve the button's native activation, not the board's Enter to edit text.
    if (event.key === "Enter" || event.key === " ") {
      event.stopPropagation();
      return;
    }
    if (event.key === "Escape" || event.key === "Tab") {
      if (!menu) return;
      trigger.focus();
      trigger.click();
      if (event.key === "Tab") return;
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      // The only item we offer is Reset the canvas.
      if (!menu) trigger.click();
      else menu.querySelector<HTMLButtonElement>(".dropdown-menu-item")?.focus();
    } else return;
    event.preventDefault();
    event.stopPropagation();
  }
  const observer = new MutationObserver(sync);
  observer.observe(board, { childList: true, subtree: true });
  sync();
  // The package handles Escape on document in capture, even when it does not close the mobile menu.
  window.addEventListener("keydown", key, true);
  return () => {
    observer.disconnect();
    window.removeEventListener("keydown", key, true);
  };
}
