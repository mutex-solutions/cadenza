/** Hears when a row link is pressed and holds what is on screen still until the click is over (still.ts). */
import { setPressed } from "./still.ts";

let line: HTMLElement | null | undefined;
function hold(row?: Element | null) {
  line?.removeAttribute("style");
  // The count can wrap above the list, or come to a line that was empty and took no room. Let it update, but give it
  // more room only after the click.
  line = row?.closest(".sidebar, .lib-main")?.querySelector<HTMLElement>(".lt-sub");
  if (line) {
    const { height, minHeight, margin } = getComputedStyle(line);
    line.style.cssText = `height:${height};min-height:${minHeight};margin:${margin};overflow:clip`;
  }
  setPressed(!!row);
}

let timer: ReturnType<typeof setTimeout> | undefined;
const heard = ({ type, target }: Event) => {
  clearTimeout(timer);
  // Other controls, such as Show, need to see the new rows as soon as they change the list.
  if (type === "pointerdown") hold(target instanceof Element ? target.closest("a.row") : null);
  // Everything that listens for the click has it first. After a touch it comes a moment after the release, or not at all.
  else timer = setTimeout(hold, type === "pointerup" ? 300 : 0);
};
for (const type of ["pointerdown", "pointerup", "click", "pointercancel", "contextmenu", "dragstart"])
  globalThis.addEventListener?.(type, heard, true);
